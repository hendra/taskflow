package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/jobs"
	"github.com/jackc/pgx/v5"
)

type DeadLetterRecord struct {
	ID           uuid.UUID       `json:"id"`
	ProjectID    uuid.UUID       `json:"project_id"`
	JobID        uuid.UUID       `json:"job_id"`
	QueueName    string          `json:"queue_name"`
	JobType      string          `json:"job_type"`
	Payload      json.RawMessage `json:"payload"`
	Error        string          `json:"error"`
	AttemptCount int             `json:"attempt_count"`
	FailedAt     time.Time       `json:"failed_at"`
	ReplayedAt   *time.Time      `json:"replayed_at,omitempty"`
	ReplayJobID  *uuid.UUID      `json:"replay_job_id,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
}

func (s *Store) ListDeadLetters(ctx context.Context, projectID uuid.UUID, limit int) ([]DeadLetterRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,job_id,queue_name,job_type,payload,error,attempt_count,failed_at,replayed_at,replay_job_id,created_at
		FROM dead_letter_records WHERE project_id=$1 ORDER BY failed_at DESC LIMIT $2`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeadLetterRecord
	for rows.Next() {
		var d DeadLetterRecord
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.JobID, &d.QueueName, &d.JobType, &d.Payload, &d.Error, &d.AttemptCount, &d.FailedAt, &d.ReplayedAt, &d.ReplayJobID, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) ReplayDeadLetter(ctx context.Context, projectID, deadLetterID uuid.UUID) (*jobs.Job, error) {
	var newJob *jobs.Job
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		var d DeadLetterRecord
		err := tx.QueryRow(ctx, `SELECT id,project_id,job_id,queue_name,job_type,payload,error,attempt_count,failed_at,replayed_at,replay_job_id,created_at
			FROM dead_letter_records WHERE id=$1 AND project_id=$2 FOR UPDATE`, deadLetterID, projectID).
			Scan(&d.ID, &d.ProjectID, &d.JobID, &d.QueueName, &d.JobType, &d.Payload, &d.Error, &d.AttemptCount, &d.FailedAt, &d.ReplayedAt, &d.ReplayJobID, &d.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		// Get original job to copy settings
		jj, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id=$1 AND project_id=$2 FOR UPDATE`, d.JobID, projectID))
		if err != nil {
			return err
		}
		// Reset job for replay (keep history/attempts)
		updated, err := scanJob(tx.QueryRow(ctx, `UPDATE jobs SET status='available', run_at=now(), next_retry_at=NULL, lease_expires_at=NULL, locked_by=NULL, locked_at=NULL,
			worker_id=NULL, completed_at=NULL, last_error='', updated_at=now() WHERE id=$1 RETURNING `+jobColumns, jj.ID))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE dead_letter_records SET replayed_at=now(), replay_job_id=$2 WHERE id=$1`, d.ID, updated.ID)
		if err != nil {
			return err
		}
		newJob = updated
		return nil
	})
	return newJob, err
}

type Analytics struct {
	TotalJobs      int            `json:"total_jobs"`
	PendingJobs    int            `json:"pending_jobs"`
	RunningJobs    int            `json:"running_jobs"`
	SucceededJobs  int            `json:"succeeded_jobs"`
	FailedJobs     int            `json:"failed_jobs"`
	DeadLetterJobs int            `json:"dead_letter_jobs"`
	CancelledJobs  int            `json:"cancelled_jobs"`
	ActiveWorkers  int            `json:"active_workers"`
	Queues         int            `json:"queues"`
	Schedules      int            `json:"schedules"`
	Workflows      int            `json:"workflows"`
	Recent24h      map[string]int `json:"recent_24h"`
}

func (s *Store) GetAnalytics(ctx context.Context, projectID uuid.UUID) (*Analytics, error) {
	a := &Analytics{Recent24h: map[string]int{}}
	err := s.Pool.QueryRow(ctx, `SELECT
		COUNT(*),
		COUNT(*) FILTER (WHERE status IN ('pending','available','retry_scheduled')),
		COUNT(*) FILTER (WHERE status IN ('running','cancellation_requested')),
		COUNT(*) FILTER (WHERE status='succeeded'),
		COUNT(*) FILTER (WHERE status='failed'),
		COUNT(*) FILTER (WHERE status='dead_letter'),
		COUNT(*) FILTER (WHERE status='cancelled')
		FROM jobs WHERE project_id=$1`, projectID).
		Scan(&a.TotalJobs, &a.PendingJobs, &a.RunningJobs, &a.SucceededJobs, &a.FailedJobs, &a.DeadLetterJobs, &a.CancelledJobs)
	if err != nil {
		return nil, err
	}
	_ = s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM workers WHERE project_id=$1 AND status='online' AND last_heartbeat_at > now() - interval '60 seconds'`, projectID).Scan(&a.ActiveWorkers)
	_ = s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM queues WHERE project_id=$1`, projectID).Scan(&a.Queues)
	_ = s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM schedule_definitions WHERE project_id=$1`, projectID).Scan(&a.Schedules)
	_ = s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM workflow_definitions WHERE project_id=$1`, projectID).Scan(&a.Workflows)
	rows, err := s.Pool.Query(ctx, `SELECT status, COUNT(*) FROM jobs WHERE project_id=$1 AND created_at > now() - interval '24 hours' GROUP BY status`, projectID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var st string
			var n int
			if err := rows.Scan(&st, &n); err == nil {
				a.Recent24h[st] = n
			}
		}
	}
	return a, nil
}
