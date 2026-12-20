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

type CreateJobParams struct {
	ProjectID      uuid.UUID
	QueueName      string
	Type           string
	Priority       int
	Payload        json.RawMessage
	Metadata       json.RawMessage
	IdempotencyKey *string
	DedupeKey      *string
	MaxAttempts    int
	TimeoutSeconds int
	RunAt          time.Time
	ExpiresAt      *time.Time
	CreatedBy      string
}

func (s *Store) EnsureDefaultQueue(ctx context.Context, projectID uuid.UUID) (*jobs.Queue, error) {
	q := &jobs.Queue{}
	err := s.Pool.QueryRow(ctx, `INSERT INTO queues (project_id,name,description)
		VALUES ($1,'default','Default queue')
		ON CONFLICT (project_id,name) DO UPDATE SET name=EXCLUDED.name
		RETURNING id,project_id,name,description,paused,max_concurrency,created_at,updated_at`, projectID).
		Scan(&q.ID, &q.ProjectID, &q.Name, &q.Description, &q.Paused, &q.MaxConcurrency, &q.CreatedAt, &q.UpdatedAt)
	return q, err
}

func (s *Store) CreateQueue(ctx context.Context, projectID uuid.UUID, name, description string, maxConcurrency int) (*jobs.Queue, error) {
	q := &jobs.Queue{}
	err := s.Pool.QueryRow(ctx, `INSERT INTO queues (project_id,name,description,max_concurrency)
		VALUES ($1,$2,$3,$4) RETURNING id,project_id,name,description,paused,max_concurrency,created_at,updated_at`,
		projectID, name, description, maxConcurrency).
		Scan(&q.ID, &q.ProjectID, &q.Name, &q.Description, &q.Paused, &q.MaxConcurrency, &q.CreatedAt, &q.UpdatedAt)
	if isUniqueViolation(err) {
		return nil, ErrConflict
	}
	return q, err
}

func (s *Store) ListQueues(ctx context.Context, projectID uuid.UUID) ([]jobs.Queue, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,description,paused,max_concurrency,created_at,updated_at
		FROM queues WHERE project_id=$1 ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []jobs.Queue
	for rows.Next() {
		var q jobs.Queue
		if err := rows.Scan(&q.ID, &q.ProjectID, &q.Name, &q.Description, &q.Paused, &q.MaxConcurrency, &q.CreatedAt, &q.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *Store) GetQueueByName(ctx context.Context, projectID uuid.UUID, name string) (*jobs.Queue, error) {
	q := &jobs.Queue{}
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,name,description,paused,max_concurrency,created_at,updated_at
		FROM queues WHERE project_id=$1 AND name=$2`, projectID, name).
		Scan(&q.ID, &q.ProjectID, &q.Name, &q.Description, &q.Paused, &q.MaxConcurrency, &q.CreatedAt, &q.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return q, err
}

func (s *Store) SetQueuePaused(ctx context.Context, projectID uuid.UUID, queueID uuid.UUID, paused bool) (*jobs.Queue, error) {
	q := &jobs.Queue{}
	err := s.Pool.QueryRow(ctx, `UPDATE queues SET paused=$3, updated_at=now() WHERE id=$1 AND project_id=$2
		RETURNING id,project_id,name,description,paused,max_concurrency,created_at,updated_at`, queueID, projectID, paused).
		Scan(&q.ID, &q.ProjectID, &q.Name, &q.Description, &q.Paused, &q.MaxConcurrency, &q.CreatedAt, &q.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return q, err
}

func (s *Store) CreateJob(ctx context.Context, p CreateJobParams) (*jobs.Job, error) {
	if p.MaxAttempts <= 0 {
		p.MaxAttempts = 5
	}
	if p.TimeoutSeconds <= 0 {
		p.TimeoutSeconds = 300
	}
	if len(p.Payload) == 0 {
		p.Payload = json.RawMessage(`{}`)
	}
	if len(p.Metadata) == 0 {
		p.Metadata = json.RawMessage(`{}`)
	}
	if p.RunAt.IsZero() {
		p.RunAt = now()
	}
	status := jobs.StatusAvailable
	if p.RunAt.After(now()) {
		status = jobs.StatusPending
	}

	var q jobs.Queue
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,name,description,paused,max_concurrency,created_at,updated_at FROM queues WHERE project_id=$1 AND name=$2`, p.ProjectID, p.QueueName).
		Scan(&q.ID, &q.ProjectID, &q.Name, &q.Description, &q.Paused, &q.MaxConcurrency, &q.CreatedAt, &q.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// auto-create queue for convenience
		qq, cerr := s.CreateQueue(ctx, p.ProjectID, p.QueueName, "", 0)
		if cerr != nil {
			// race: try fetch again
			err2 := s.Pool.QueryRow(ctx, `SELECT id,project_id,name,description,paused,max_concurrency,created_at,updated_at FROM queues WHERE project_id=$1 AND name=$2`, p.ProjectID, p.QueueName).
				Scan(&q.ID, &q.ProjectID, &q.Name, &q.Description, &q.Paused, &q.MaxConcurrency, &q.CreatedAt, &q.UpdatedAt)
			if err2 != nil {
				return nil, cerr
			}
		} else {
			q = *qq
		}
	} else if err != nil {
		return nil, err
	}

	j := &jobs.Job{}
	err = s.Pool.QueryRow(ctx, `INSERT INTO jobs (
		project_id,queue_id,queue_name,type,status,priority,payload,metadata,idempotency_key,dedupe_key,
		max_attempts,timeout_seconds,run_at,expires_at,created_by
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	RETURNING id,project_id,queue_id,queue_name,type,status,priority,payload,result,last_error,metadata,idempotency_key,dedupe_key,
		max_attempts,attempt_count,timeout_seconds,run_at,lease_expires_at,next_retry_at,locked_by,fencing_token,worker_id,cancel_requested_at,started_at,completed_at,expires_at,created_by,created_at,updated_at`,
		p.ProjectID, q.ID, q.Name, p.Type, status, p.Priority, p.Payload, p.Metadata, p.IdempotencyKey, p.DedupeKey,
		p.MaxAttempts, p.TimeoutSeconds, p.RunAt, p.ExpiresAt, p.CreatedBy).
		Scan(&j.ID, &j.ProjectID, &j.QueueID, &j.QueueName, &j.Type, &j.Status, &j.Priority, &j.Payload, &j.Result, &j.LastError, &j.Metadata, &j.IdempotencyKey, &j.DedupeKey,
			&j.MaxAttempts, &j.AttemptCount, &j.TimeoutSeconds, &j.RunAt, &j.LeaseExpiresAt, &j.NextRetryAt, &j.LockedBy, &j.FencingToken, &j.WorkerID, &j.CancelRequestedAt, &j.StartedAt, &j.CompletedAt, &j.ExpiresAt, &j.CreatedBy, &j.CreatedAt, &j.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) && p.IdempotencyKey != nil {
			// return existing job for idempotency
			existing, gerr := s.GetJobByIdempotencyKey(ctx, p.ProjectID, *p.IdempotencyKey)
			if gerr == nil {
				return existing, nil
			}
		}
		if isUniqueViolation(err) {
			return nil, ErrConflict
		}
		return nil, err
	}
	return j, nil
}

func (s *Store) GetJobByIdempotencyKey(ctx context.Context, projectID uuid.UUID, key string) (*jobs.Job, error) {
	return s.getJobBy(ctx, `SELECT `+jobColumns+` FROM jobs WHERE project_id=$1 AND idempotency_key=$2`, projectID, key)
}

const jobColumns = `id,project_id,queue_id,queue_name,type,status,priority,payload,result,last_error,metadata,idempotency_key,dedupe_key,
max_attempts,attempt_count,timeout_seconds,run_at,lease_expires_at,next_retry_at,locked_by,fencing_token,worker_id,cancel_requested_at,started_at,completed_at,expires_at,created_by,created_at,updated_at`

func scanJob(row pgx.Row) (*jobs.Job, error) {
	j := &jobs.Job{}
	err := row.Scan(&j.ID, &j.ProjectID, &j.QueueID, &j.QueueName, &j.Type, &j.Status, &j.Priority, &j.Payload, &j.Result, &j.LastError, &j.Metadata, &j.IdempotencyKey, &j.DedupeKey,
		&j.MaxAttempts, &j.AttemptCount, &j.TimeoutSeconds, &j.RunAt, &j.LeaseExpiresAt, &j.NextRetryAt, &j.LockedBy, &j.FencingToken, &j.WorkerID, &j.CancelRequestedAt, &j.StartedAt, &j.CompletedAt, &j.ExpiresAt, &j.CreatedBy, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return j, err
}

func (s *Store) getJobBy(ctx context.Context, query string, args ...any) (*jobs.Job, error) {
	return scanJob(s.Pool.QueryRow(ctx, query, args...))
}

func (s *Store) GetJob(ctx context.Context, projectID, jobID uuid.UUID) (*jobs.Job, error) {
	return s.getJobBy(ctx, `SELECT `+jobColumns+` FROM jobs WHERE project_id=$1 AND id=$2`, projectID, jobID)
}

func (s *Store) GetJobByIDOnly(ctx context.Context, jobID uuid.UUID) (*jobs.Job, error) {
	return s.getJobBy(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id=$1`, jobID)
}

type ListJobsParams struct {
	ProjectID uuid.UUID
	Queue     string
	Status    string
	Type      string
	Limit     int
	Offset    int
}

func (s *Store) ListJobs(ctx context.Context, p ListJobsParams) ([]jobs.Job, int, error) {
	if p.Limit <= 0 || p.Limit > 200 {
		p.Limit = 50
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	where := "WHERE project_id=$1"
	args := []any{p.ProjectID}
	n := 2
	if p.Queue != "" {
		where += fmt.Sprintf(" AND queue_name=$%d", n)
		args = append(args, p.Queue)
		n++
	}
	if p.Status != "" {
		where += fmt.Sprintf(" AND status=$%d", n)
		args = append(args, p.Status)
		n++
	}
	if p.Type != "" {
		where += fmt.Sprintf(" AND type=$%d", n)
		args = append(args, p.Type)
		n++
	}
	var total int
	if err := s.Pool.QueryRow(ctx, "SELECT COUNT(*) FROM jobs "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, p.Limit, p.Offset)
	query := "SELECT " + jobColumns + " FROM jobs " + where + fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d OFFSET $%d", n, n+1)
	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []jobs.Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *j)
	}
	return out, total, rows.Err()
}

func (s *Store) CancelJob(ctx context.Context, projectID, jobID uuid.UUID) (*jobs.Job, error) {
	var j *jobs.Job
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE project_id=$1 AND id=$2 FOR UPDATE`, projectID, jobID)
		jj, err := scanJob(row)
		if err != nil {
			return err
		}
		switch jj.Status {
		case jobs.StatusPending, jobs.StatusAvailable, jobs.StatusRetryScheduled:
			jj2, err := scanJob(tx.QueryRow(ctx, `UPDATE jobs SET status='cancelled', cancel_requested_at=now(), completed_at=now(), updated_at=now() WHERE id=$1
				RETURNING `+jobColumns, jobID))
			if err != nil {
				return err
			}
			j = jj2
			return nil
		case jobs.StatusRunning, jobs.StatusCancellationRequested:
			jj2, err := scanJob(tx.QueryRow(ctx, `UPDATE jobs SET status='cancellation_requested', cancel_requested_at=now(), updated_at=now() WHERE id=$1
				RETURNING `+jobColumns, jobID))
			if err != nil {
				return err
			}
			j = jj2
			return nil
		case jobs.StatusCancelled:
			j = jj
			return nil
		default:
			return fmt.Errorf("%w: cannot cancel job in status %s", ErrInvalidState, jj.Status)
		}
	})
	return j, err
}

func (s *Store) RetryJob(ctx context.Context, projectID, jobID uuid.UUID) (*jobs.Job, error) {
	var j *jobs.Job
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		jj, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE project_id=$1 AND id=$2 FOR UPDATE`, projectID, jobID))
		if err != nil {
			return err
		}
		if jj.Status != jobs.StatusFailed && jj.Status != jobs.StatusDeadLetter && jj.Status != jobs.StatusCancelled {
			return fmt.Errorf("%w: can only retry failed/dead_letter/cancelled jobs", ErrInvalidState)
		}
		j2, err := scanJob(tx.QueryRow(ctx, `UPDATE jobs SET status='available', run_at=now(), next_retry_at=NULL, lease_expires_at=NULL, locked_by=NULL, locked_at=NULL,
			worker_id=NULL, completed_at=NULL, last_error='', updated_at=now()
			WHERE id=$1 RETURNING `+jobColumns, jobID))
		if err != nil {
			return err
		}
		j = j2
		return nil
	})
	return j, err
}
