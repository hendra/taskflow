package jobs

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusPending               Status = "pending"
	StatusAvailable             Status = "available"
	StatusRunning               Status = "running"
	StatusSucceeded             Status = "succeeded"
	StatusRetryScheduled        Status = "retry_scheduled"
	StatusFailed                Status = "failed"
	StatusDeadLetter            Status = "dead_letter"
	StatusCancellationRequested Status = "cancellation_requested"
	StatusCancelled             Status = "cancelled"
)

func (s Status) IsTerminal() bool {
	switch s {
	case StatusSucceeded, StatusFailed, StatusDeadLetter, StatusCancelled:
		return true
	default:
		return false
	}
}

func CanTransition(from, to Status) bool {
	switch from {
	case StatusPending:
		return to == StatusAvailable || to == StatusCancelled
	case StatusAvailable:
		return to == StatusRunning || to == StatusCancelled || to == StatusPending
	case StatusRunning:
		return to == StatusSucceeded || to == StatusRetryScheduled || to == StatusFailed || to == StatusDeadLetter || to == StatusCancellationRequested || to == StatusCancelled
	case StatusRetryScheduled:
		return to == StatusAvailable || to == StatusDeadLetter || to == StatusCancelled || to == StatusFailed
	case StatusCancellationRequested:
		return to == StatusCancelled || to == StatusSucceeded || to == StatusRetryScheduled || to == StatusFailed || to == StatusDeadLetter
	case StatusSucceeded, StatusFailed, StatusDeadLetter, StatusCancelled:
		return false
	default:
		return false
	}
}

type Job struct {
	ID                uuid.UUID       `json:"id"`
	ProjectID         uuid.UUID       `json:"project_id"`
	QueueID           uuid.UUID       `json:"queue_id"`
	QueueName         string          `json:"queue_name"`
	Type              string          `json:"type"`
	Status            Status          `json:"status"`
	Priority          int             `json:"priority"`
	Payload           json.RawMessage `json:"payload"`
	Result            json.RawMessage `json:"result,omitempty"`
	LastError         string          `json:"last_error,omitempty"`
	Metadata          json.RawMessage `json:"metadata,omitempty"`
	IdempotencyKey    *string         `json:"idempotency_key,omitempty"`
	DedupeKey         *string         `json:"dedupe_key,omitempty"`
	MaxAttempts       int             `json:"max_attempts"`
	AttemptCount      int             `json:"attempt_count"`
	TimeoutSeconds    int             `json:"timeout_seconds"`
	RunAt             time.Time       `json:"run_at"`
	LeaseExpiresAt    *time.Time      `json:"lease_expires_at,omitempty"`
	NextRetryAt       *time.Time      `json:"next_retry_at,omitempty"`
	LockedBy          *uuid.UUID      `json:"locked_by,omitempty"`
	FencingToken      int64           `json:"fencing_token"`
	WorkerID          *uuid.UUID      `json:"worker_id,omitempty"`
	CancelRequestedAt *time.Time      `json:"cancel_requested_at,omitempty"`
	StartedAt         *time.Time      `json:"started_at,omitempty"`
	CompletedAt       *time.Time      `json:"completed_at,omitempty"`
	ExpiresAt         *time.Time      `json:"expires_at,omitempty"`
	CreatedBy         string          `json:"created_by,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type Attempt struct {
	ID            uuid.UUID       `json:"id"`
	JobID         uuid.UUID       `json:"job_id"`
	ProjectID     uuid.UUID       `json:"project_id"`
	AttemptNumber int             `json:"attempt_number"`
	Status        string          `json:"status"`
	WorkerID      *uuid.UUID      `json:"worker_id,omitempty"`
	LeaseToken    *uuid.UUID      `json:"lease_token,omitempty"`
	FencingToken  int64           `json:"fencing_token"`
	StartedAt     time.Time       `json:"started_at"`
	CompletedAt   *time.Time      `json:"completed_at,omitempty"`
	DurationMS    *int64          `json:"duration_ms,omitempty"`
	Error         string          `json:"error,omitempty"`
	Result        json.RawMessage `json:"result,omitempty"`
}

type Queue struct {
	ID             uuid.UUID `json:"id"`
	ProjectID      uuid.UUID `json:"project_id"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	Paused         bool      `json:"paused"`
	MaxConcurrency int       `json:"max_concurrency"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}
