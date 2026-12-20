package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/jobs"
	"github.com/jackc/pgx/v5"
)

type ClaimParams struct {
	ProjectID    uuid.UUID
	WorkerID     uuid.UUID
	Queues       []string
	LeaseSeconds int
}

type ClaimedJob struct {
	Job        jobs.Job  `json:"job"`
	LeaseToken uuid.UUID `json:"lease_token"`
	AttemptID  uuid.UUID `json:"attempt_id"`
}

func (s *Store) ClaimJob(ctx context.Context, p ClaimParams) (*ClaimedJob, error) {
	if p.LeaseSeconds <= 0 {
		p.LeaseSeconds = 30
	}
	leaseToken := uuid.New()
	now := now()
	leaseExpires := now.Add(time.Duration(p.LeaseSeconds) * time.Second)

	var out *ClaimedJob
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		// Move due pending/retry_scheduled jobs to available (limited sweep)
		_, _ = tx.Exec(ctx, `UPDATE jobs SET status='available', updated_at=now()
			WHERE project_id=$1 AND status='pending' AND run_at <= now()`, p.ProjectID)
		_, _ = tx.Exec(ctx, `UPDATE jobs SET status='available', next_retry_at=NULL, updated_at=now()
			WHERE project_id=$1 AND status='retry_scheduled' AND next_retry_at <= now()`, p.ProjectID)
		// Recover expired running leases (stale workers)
		_, _ = tx.Exec(ctx, `UPDATE jobs j SET status='retry_scheduled', next_retry_at=now(), updated_at=now(), last_error=COALESCE(NULLIF(j.last_error,''),'lease expired')
			WHERE j.project_id=$1 AND j.status='running' AND j.lease_expires_at IS NOT NULL AND j.lease_expires_at < now()`, p.ProjectID)

		args := []any{p.ProjectID}
		qFilter := ""
		if len(p.Queues) > 0 {
			args = append(args, p.Queues)
			qFilter = fmt.Sprintf(" AND j.queue_name = ANY($%d)", len(args))
		}
		// Select candidate job
		row := tx.QueryRow(ctx, `SELECT j.id FROM jobs j
			JOIN queues q ON q.id=j.queue_id
			WHERE j.project_id=$1
			  AND j.status='available'
			  AND j.run_at <= now()
			  AND (j.expires_at IS NULL OR j.expires_at > now())
			  AND q.paused = FALSE
			  `+qFilter+`
			ORDER BY j.priority DESC, j.run_at ASC, j.created_at ASC
			FOR UPDATE OF j SKIP LOCKED
			LIMIT 1`, args...)
		var jobID uuid.UUID
		if err := row.Scan(&jobID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}

		jrow := tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id=$1 FOR UPDATE`, jobID)
		jj, err := scanJob(jrow)
		if err != nil {
			return err
		}
		if jj.Status != jobs.StatusAvailable {
			return nil
		}
		attemptNum := jj.AttemptCount + 1
		fencing := jj.FencingToken + 1
		updated, err := scanJob(tx.QueryRow(ctx, `UPDATE jobs SET
			status='running', attempt_count=$2, started_at=COALESCE(started_at, now()), locked_by=$3, locked_at=now(),
			worker_id=$3, lease_expires_at=$4, fencing_token=$5, updated_at=now(), next_retry_at=NULL
			WHERE id=$1 AND status='available'
			RETURNING `+jobColumns, jobID, attemptNum, p.WorkerID, leaseExpires, fencing))
		if err != nil {
			return err
		}

		var attemptID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO job_attempts (job_id,project_id,attempt_number,status,worker_id,lease_token,fencing_token,started_at)
			VALUES ($1,$2,$3,'running',$4,$5,$6,$7) RETURNING id`,
			jobID, p.ProjectID, attemptNum, p.WorkerID, leaseToken, fencing, now).Scan(&attemptID); err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `INSERT INTO job_leases (job_id,project_id,worker_id,lease_token,fencing_token,expires_at,heartbeat_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (job_id) DO UPDATE SET worker_id=EXCLUDED.worker_id, lease_token=EXCLUDED.lease_token, fencing_token=EXCLUDED.fencing_token, expires_at=EXCLUDED.expires_at, heartbeat_at=EXCLUDED.heartbeat_at`,
			jobID, p.ProjectID, p.WorkerID, leaseToken, fencing, leaseExpires, now)
		if err != nil {
			return err
		}

		out = &ClaimedJob{Job: *updated, LeaseToken: leaseToken, AttemptID: attemptID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

type HeartbeatParams struct {
	ProjectID    uuid.UUID
	JobID        uuid.UUID
	WorkerID     uuid.UUID
	LeaseToken   uuid.UUID
	FencingToken int64
	LeaseSeconds int
}

func (s *Store) HeartbeatJob(ctx context.Context, p HeartbeatParams) (*jobs.Job, error) {
	if p.LeaseSeconds <= 0 {
		p.LeaseSeconds = 30
	}
	leaseExpires := now().Add(time.Duration(p.LeaseSeconds) * time.Second)
	var out *jobs.Job
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		jj, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id=$1 AND project_id=$2 FOR UPDATE`, p.JobID, p.ProjectID))
		if err != nil {
			return err
		}
		if jj.Status != jobs.StatusRunning && jj.Status != jobs.StatusCancellationRequested {
			return fmt.Errorf("%w: job not running", ErrInvalidState)
		}
		// Validate lease ownership and fencing
		var leaseToken uuid.UUID
		var fencing int64
		var workerID uuid.UUID
		err = tx.QueryRow(ctx, `SELECT worker_id, lease_token, fencing_token FROM job_leases WHERE job_id=$1 FOR UPDATE`, p.JobID).
			Scan(&workerID, &leaseToken, &fencing)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrLeaseConflict
		}
		if err != nil {
			return err
		}
		if workerID != p.WorkerID || leaseToken != p.LeaseToken || fencing != p.FencingToken {
			return ErrLeaseConflict
		}
		if jj.FencingToken != p.FencingToken {
			return ErrLeaseConflict
		}
		_, err = tx.Exec(ctx, `UPDATE job_leases SET expires_at=$2, heartbeat_at=now() WHERE job_id=$1`, p.JobID, leaseExpires)
		if err != nil {
			return err
		}
		updated, err := scanJob(tx.QueryRow(ctx, `UPDATE jobs SET lease_expires_at=$2, updated_at=now() WHERE id=$1 RETURNING `+jobColumns, p.JobID, leaseExpires))
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	return out, err
}

type CompleteJobParams struct {
	ProjectID    uuid.UUID
	JobID        uuid.UUID
	WorkerID     uuid.UUID
	LeaseToken   uuid.UUID
	FencingToken int64
	Result       json.RawMessage
}

func (s *Store) CompleteJob(ctx context.Context, p CompleteJobParams) (*jobs.Job, error) {
	if len(p.Result) == 0 {
		p.Result = json.RawMessage(`{}`)
	}
	var out *jobs.Job
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		jj, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id=$1 AND project_id=$2 FOR UPDATE`, p.JobID, p.ProjectID))
		if err != nil {
			return err
		}
		if jj.Status != jobs.StatusRunning && jj.Status != jobs.StatusCancellationRequested {
			return fmt.Errorf("%w: job not running", ErrInvalidState)
		}
		if err := validateLeaseTx(ctx, tx, p.JobID, p.WorkerID, p.LeaseToken, p.FencingToken, jj.FencingToken); err != nil {
			return err
		}
		finalStatus := jobs.StatusSucceeded
		if jj.Status == jobs.StatusCancellationRequested {
			// Worker finished despite cancellation request; mark as succeeded to preserve completed work.
			finalStatus = jobs.StatusSucceeded
		}
		updated, err := scanJob(tx.QueryRow(ctx, `UPDATE jobs SET status=$2, result=$3, completed_at=now(), updated_at=now(), lease_expires_at=NULL, next_retry_at=NULL
			WHERE id=$1 RETURNING `+jobColumns, p.JobID, finalStatus, p.Result))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE job_attempts SET status='succeeded', completed_at=now(), duration_ms=$2, result=$3
			WHERE job_id=$1 AND fencing_token=$4 AND status='running'`, p.JobID, time.Since(*startedAtOrNow(jj)).Milliseconds(), p.Result, p.FencingToken)
		if err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, `DELETE FROM job_leases WHERE job_id=$1`, p.JobID)
		out = updated
		return nil
	})
	return out, err
}

func startedAtOrNow(j *jobs.Job) *time.Time {
	if j.StartedAt != nil {
		return j.StartedAt
	}
	t := now()
	return &t
}

func validateLeaseTx(ctx context.Context, tx pgx.Tx, jobID, workerID, leaseToken uuid.UUID, fencingToken, jobFencing int64) error {
	var lt uuid.UUID
	var ft int64
	var wid uuid.UUID
	err := tx.QueryRow(ctx, `SELECT worker_id, lease_token, fencing_token FROM job_leases WHERE job_id=$1 FOR UPDATE`, jobID).Scan(&wid, &lt, &ft)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrLeaseConflict
	}
	if err != nil {
		return err
	}
	if wid != workerID || lt != leaseToken || ft != fencingToken || jobFencing != fencingToken {
		return ErrLeaseConflict
	}
	return nil
}

type FailJobParams struct {
	ProjectID    uuid.UUID
	JobID        uuid.UUID
	WorkerID     uuid.UUID
	LeaseToken   uuid.UUID
	FencingToken int64
	Error        string
	Retryable    bool
	RetryDelay   time.Duration
}

func (s *Store) FailJob(ctx context.Context, p FailJobParams) (*jobs.Job, error) {
	var out *jobs.Job
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		jj, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id=$1 AND project_id=$2 FOR UPDATE`, p.JobID, p.ProjectID))
		if err != nil {
			return err
		}
		if jj.Status != jobs.StatusRunning && jj.Status != jobs.StatusCancellationRequested {
			return fmt.Errorf("%w: job not running", ErrInvalidState)
		}
		if err := validateLeaseTx(ctx, tx, p.JobID, p.WorkerID, p.LeaseToken, p.FencingToken, jj.FencingToken); err != nil {
			return err
		}

		shouldRetry := p.Retryable && jj.AttemptCount < jj.MaxAttempts
		var status jobs.Status
		var nextRetryAt *time.Time
		if shouldRetry {
			status = jobs.StatusRetryScheduled
			t := now().Add(p.RetryDelay)
			nextRetryAt = &t
		} else {
			status = jobs.StatusDeadLetter
		}

		updated, err := scanJob(tx.QueryRow(ctx, `UPDATE jobs SET status=$2, last_error=$3, next_retry_at=$4, completed_at=CASE WHEN $2='dead_letter' THEN now() ELSE NULL END,
			lease_expires_at=NULL, updated_at=now() WHERE id=$1 RETURNING `+jobColumns, p.JobID, status, p.Error, nextRetryAt))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE job_attempts SET status='failed', completed_at=now(), duration_ms=$2, error=$3
			WHERE job_id=$1 AND fencing_token=$4 AND status='running'`, p.JobID, time.Since(*startedAtOrNow(jj)).Milliseconds(), p.Error, p.FencingToken)
		if err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, `DELETE FROM job_leases WHERE job_id=$1`, p.JobID)

		if status == jobs.StatusDeadLetter {
			_, err = tx.Exec(ctx, `INSERT INTO dead_letter_records (project_id,job_id,queue_name,job_type,payload,error,attempt_count,failed_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,now())`, jj.ProjectID, jj.ID, jj.QueueName, jj.Type, jj.Payload, p.Error, jj.AttemptCount)
			if err != nil {
				return err
			}
		}
		out = updated
		return nil
	})
	return out, err
}

func (s *Store) RecoverExpiredLeases(ctx context.Context, projectID *uuid.UUID) (int, error) {
	// Find expired running jobs and reschedule/fail them.
	query := `SELECT ` + jobColumns + ` FROM jobs WHERE status='running' AND lease_expires_at IS NOT NULL AND lease_expires_at < now()`
	args := []any{}
	if projectID != nil {
		query += ` AND project_id=$1`
		args = append(args, *projectID)
	}
	query += ` LIMIT 100`
	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return 0, err
		}
		ids = append(ids, j.ID)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	count := 0
	for _, id := range ids {
		err := s.WithTx(ctx, func(tx pgx.Tx) error {
			jj, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id=$1 FOR UPDATE`, id))
			if err != nil {
				return err
			}
			if jj.Status != jobs.StatusRunning || jj.LeaseExpiresAt == nil || !jj.LeaseExpiresAt.Before(now()) {
				return nil
			}
			shouldRetry := jj.AttemptCount < jj.MaxAttempts
			var status jobs.Status
			var nextRetryAt *time.Time
			if shouldRetry {
				status = jobs.StatusRetryScheduled
				t := now().Add(time.Duration(jj.AttemptCount) * time.Second) // simple backoff
				nextRetryAt = &t
			} else {
				status = jobs.StatusDeadLetter
			}
			_, err = tx.Exec(ctx, `UPDATE jobs SET status=$2, last_error=$3, next_retry_at=$4, lease_expires_at=NULL, updated_at=now(),
				completed_at=CASE WHEN $2='dead_letter' THEN now() ELSE completed_at END WHERE id=$1`, id, status, "lease expired", nextRetryAt)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE job_attempts SET status='timed_out', completed_at=now(), error='lease expired' WHERE job_id=$1 AND status='running'`, id)
			if err != nil {
				return err
			}
			_, _ = tx.Exec(ctx, `DELETE FROM job_leases WHERE job_id=$1`, id)
			if status == jobs.StatusDeadLetter {
				_, err = tx.Exec(ctx, `INSERT INTO dead_letter_records (project_id,job_id,queue_name,job_type,payload,error,attempt_count,failed_at)
					VALUES ($1,$2,$3,$4,$5,$6,$7,now())`, jj.ProjectID, jj.ID, jj.QueueName, jj.Type, jj.Payload, "lease expired", jj.AttemptCount)
				if err != nil {
					return err
				}
			}
			return nil
		})
		if err == nil {
			count++
		}
	}
	return count, nil
}

func (s *Store) PromoteDueJobs(ctx context.Context) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE jobs SET status='available', updated_at=now() WHERE status='pending' AND run_at <= now()`)
	if err != nil {
		return 0, err
	}
	n := tag.RowsAffected()
	tag2, err := s.Pool.Exec(ctx, `UPDATE jobs SET status='available', next_retry_at=NULL, updated_at=now() WHERE status='retry_scheduled' AND next_retry_at <= now()`)
	if err != nil {
		return n, err
	}
	return n + tag2.RowsAffected(), nil
}

func (s *Store) ListJobAttempts(ctx context.Context, projectID, jobID uuid.UUID) ([]jobs.Attempt, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,job_id,project_id,attempt_number,status,worker_id,lease_token,fencing_token,started_at,completed_at,duration_ms,error,result
		FROM job_attempts WHERE project_id=$1 AND job_id=$2 ORDER BY attempt_number DESC`, projectID, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []jobs.Attempt
	for rows.Next() {
		var a jobs.Attempt
		if err := rows.Scan(&a.ID, &a.JobID, &a.ProjectID, &a.AttemptNumber, &a.Status, &a.WorkerID, &a.LeaseToken, &a.FencingToken, &a.StartedAt, &a.CompletedAt, &a.DurationMS, &a.Error, &a.Result); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
