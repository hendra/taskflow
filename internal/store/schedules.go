package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Schedule struct {
	ID                      uuid.UUID       `json:"id"`
	ProjectID               uuid.UUID       `json:"project_id"`
	Name                    string          `json:"name"`
	Description             string          `json:"description"`
	QueueName               string          `json:"queue_name"`
	JobType                 string          `json:"job_type"`
	Payload                 json.RawMessage `json:"payload"`
	CronExpr                string          `json:"cron_expr"`
	Timezone                string          `json:"timezone"`
	Enabled                 bool            `json:"enabled"`
	Paused                  bool            `json:"paused"`
	OverlapPolicy           string          `json:"overlap_policy"`
	CatchupPolicy           string          `json:"catchup_policy"`
	MaxAttempts             int             `json:"max_attempts"`
	TimeoutSeconds          int             `json:"timeout_seconds"`
	NextRunAt               *time.Time      `json:"next_run_at,omitempty"`
	LastRunAt               *time.Time      `json:"last_run_at,omitempty"`
	LastScheduledOccurrence *time.Time      `json:"last_scheduled_occurrence,omitempty"`
	CreatedBy               string          `json:"created_by"`
	CreatedAt               time.Time       `json:"created_at"`
	UpdatedAt               time.Time       `json:"updated_at"`
}

type ScheduleOccurrence struct {
	ID          uuid.UUID  `json:"id"`
	ScheduleID  uuid.UUID  `json:"schedule_id"`
	ProjectID   uuid.UUID  `json:"project_id"`
	ScheduledAt time.Time  `json:"scheduled_at"`
	Status      string     `json:"status"`
	JobID       *uuid.UUID `json:"job_id,omitempty"`
	Error       string     `json:"error,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (s *Store) CreateSchedule(ctx context.Context, sc Schedule) (*Schedule, error) {
	if sc.Payload == nil {
		sc.Payload = json.RawMessage(`{}`)
	}
	o := &Schedule{}
	err := s.Pool.QueryRow(ctx, `INSERT INTO schedule_definitions
		(project_id,name,description,queue_name,job_type,payload,cron_expr,timezone,enabled,paused,overlap_policy,catchup_policy,max_attempts,timeout_seconds,next_run_at,created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		RETURNING id,project_id,name,description,queue_name,job_type,payload,cron_expr,timezone,enabled,paused,overlap_policy,catchup_policy,max_attempts,timeout_seconds,next_run_at,last_run_at,last_scheduled_occurrence,created_by,created_at,updated_at`,
		sc.ProjectID, sc.Name, sc.Description, sc.QueueName, sc.JobType, sc.Payload, sc.CronExpr, sc.Timezone, sc.Enabled, sc.Paused, sc.OverlapPolicy, sc.CatchupPolicy, sc.MaxAttempts, sc.TimeoutSeconds, sc.NextRunAt, sc.CreatedBy).
		Scan(&o.ID, &o.ProjectID, &o.Name, &o.Description, &o.QueueName, &o.JobType, &o.Payload, &o.CronExpr, &o.Timezone, &o.Enabled, &o.Paused, &o.OverlapPolicy, &o.CatchupPolicy, &o.MaxAttempts, &o.TimeoutSeconds, &o.NextRunAt, &o.LastRunAt, &o.LastScheduledOccurrence, &o.CreatedBy, &o.CreatedAt, &o.UpdatedAt)
	if isUniqueViolation(err) {
		return nil, ErrConflict
	}
	return o, err
}

func (s *Store) ListSchedules(ctx context.Context, projectID uuid.UUID) ([]Schedule, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,description,queue_name,job_type,payload,cron_expr,timezone,enabled,paused,overlap_policy,catchup_policy,max_attempts,timeout_seconds,next_run_at,last_run_at,last_scheduled_occurrence,created_by,created_at,updated_at
		FROM schedule_definitions WHERE project_id=$1 ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Schedule
	for rows.Next() {
		var sc Schedule
		if err := rows.Scan(&sc.ID, &sc.ProjectID, &sc.Name, &sc.Description, &sc.QueueName, &sc.JobType, &sc.Payload, &sc.CronExpr, &sc.Timezone, &sc.Enabled, &sc.Paused, &sc.OverlapPolicy, &sc.CatchupPolicy, &sc.MaxAttempts, &sc.TimeoutSeconds, &sc.NextRunAt, &sc.LastRunAt, &sc.LastScheduledOccurrence, &sc.CreatedBy, &sc.CreatedAt, &sc.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (s *Store) GetSchedule(ctx context.Context, projectID, id uuid.UUID) (*Schedule, error) {
	sc := &Schedule{}
	err := s.Pool.QueryRow(ctx, `SELECT id,project_id,name,description,queue_name,job_type,payload,cron_expr,timezone,enabled,paused,overlap_policy,catchup_policy,max_attempts,timeout_seconds,next_run_at,last_run_at,last_scheduled_occurrence,created_by,created_at,updated_at
		FROM schedule_definitions WHERE project_id=$1 AND id=$2`, projectID, id).
		Scan(&sc.ID, &sc.ProjectID, &sc.Name, &sc.Description, &sc.QueueName, &sc.JobType, &sc.Payload, &sc.CronExpr, &sc.Timezone, &sc.Enabled, &sc.Paused, &sc.OverlapPolicy, &sc.CatchupPolicy, &sc.MaxAttempts, &sc.TimeoutSeconds, &sc.NextRunAt, &sc.LastRunAt, &sc.LastScheduledOccurrence, &sc.CreatedBy, &sc.CreatedAt, &sc.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return sc, err
}

func (s *Store) UpdateSchedule(ctx context.Context, projectID, id uuid.UUID, enabled, paused *bool, cronExpr, timezone, queueName *string, nextRunAt *time.Time) (*Schedule, error) {
	// Simple dynamic update
	sc, err := s.GetSchedule(ctx, projectID, id)
	if err != nil {
		return nil, err
	}
	if enabled != nil {
		sc.Enabled = *enabled
	}
	if paused != nil {
		sc.Paused = *paused
	}
	if cronExpr != nil {
		sc.CronExpr = *cronExpr
	}
	if timezone != nil {
		sc.Timezone = *timezone
	}
	if queueName != nil {
		sc.QueueName = *queueName
	}
	if nextRunAt != nil {
		sc.NextRunAt = nextRunAt
	}
	err = s.Pool.QueryRow(ctx, `UPDATE schedule_definitions SET enabled=$3,paused=$4,cron_expr=$5,timezone=$6,queue_name=$7,next_run_at=$8,updated_at=now()
		WHERE project_id=$1 AND id=$2
		RETURNING id,project_id,name,description,queue_name,job_type,payload,cron_expr,timezone,enabled,paused,overlap_policy,catchup_policy,max_attempts,timeout_seconds,next_run_at,last_run_at,last_scheduled_occurrence,created_by,created_at,updated_at`,
		projectID, id, sc.Enabled, sc.Paused, sc.CronExpr, sc.Timezone, sc.QueueName, sc.NextRunAt).
		Scan(&sc.ID, &sc.ProjectID, &sc.Name, &sc.Description, &sc.QueueName, &sc.JobType, &sc.Payload, &sc.CronExpr, &sc.Timezone, &sc.Enabled, &sc.Paused, &sc.OverlapPolicy, &sc.CatchupPolicy, &sc.MaxAttempts, &sc.TimeoutSeconds, &sc.NextRunAt, &sc.LastRunAt, &sc.LastScheduledOccurrence, &sc.CreatedBy, &sc.CreatedAt, &sc.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return sc, err
}

func (s *Store) DeleteSchedule(ctx context.Context, projectID, id uuid.UUID) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM schedule_definitions WHERE project_id=$1 AND id=$2`, projectID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DueSchedules(ctx context.Context, limit int) ([]Schedule, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,description,queue_name,job_type,payload,cron_expr,timezone,enabled,paused,overlap_policy,catchup_policy,max_attempts,timeout_seconds,next_run_at,last_run_at,last_scheduled_occurrence,created_by,created_at,updated_at
		FROM schedule_definitions WHERE enabled=TRUE AND paused=FALSE AND next_run_at IS NOT NULL AND next_run_at <= now()
		ORDER BY next_run_at ASC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Schedule
	for rows.Next() {
		var sc Schedule
		if err := rows.Scan(&sc.ID, &sc.ProjectID, &sc.Name, &sc.Description, &sc.QueueName, &sc.JobType, &sc.Payload, &sc.CronExpr, &sc.Timezone, &sc.Enabled, &sc.Paused, &sc.OverlapPolicy, &sc.CatchupPolicy, &sc.MaxAttempts, &sc.TimeoutSeconds, &sc.NextRunAt, &sc.LastRunAt, &sc.LastScheduledOccurrence, &sc.CreatedBy, &sc.CreatedAt, &sc.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (s *Store) RecordScheduleOccurrence(ctx context.Context, scheduleID, projectID uuid.UUID, scheduledAt time.Time, status string, jobID *uuid.UUID, errMsg string) (*ScheduleOccurrence, error) {
	o := &ScheduleOccurrence{}
	err := s.Pool.QueryRow(ctx, `INSERT INTO schedule_occurrences (schedule_id,project_id,scheduled_at,status,job_id,error)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (schedule_id,scheduled_at) DO UPDATE SET status=EXCLUDED.status, job_id=COALESCE(EXCLUDED.job_id,schedule_occurrences.job_id), error=EXCLUDED.error
		RETURNING id,schedule_id,project_id,scheduled_at,status,job_id,error,created_at`,
		scheduleID, projectID, scheduledAt, status, jobID, errMsg).
		Scan(&o.ID, &o.ScheduleID, &o.ProjectID, &o.ScheduledAt, &o.Status, &o.JobID, &o.Error, &o.CreatedAt)
	return o, err
}

func (s *Store) AdvanceSchedule(ctx context.Context, projectID, scheduleID uuid.UUID, lastRun, lastOccurrence, nextRun *time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE schedule_definitions SET last_run_at=$3,last_scheduled_occurrence=$4,next_run_at=$5,updated_at=now() WHERE project_id=$1 AND id=$2`,
		projectID, scheduleID, lastRun, lastOccurrence, nextRun)
	return err
}

func (s *Store) ListScheduleOccurrences(ctx context.Context, projectID, scheduleID uuid.UUID, limit int) ([]ScheduleOccurrence, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,schedule_id,project_id,scheduled_at,status,job_id,error,created_at FROM schedule_occurrences WHERE project_id=$1 AND schedule_id=$2 ORDER BY scheduled_at DESC LIMIT $3`, projectID, scheduleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScheduleOccurrence
	for rows.Next() {
		var o ScheduleOccurrence
		if err := rows.Scan(&o.ID, &o.ScheduleID, &o.ProjectID, &o.ScheduledAt, &o.Status, &o.JobID, &o.Error, &o.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
