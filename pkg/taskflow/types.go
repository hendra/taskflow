package taskflow

import "encoding/json"

type Job struct {
	ID           string          `json:"id"`
	ProjectID    string          `json:"project_id"`
	QueueName    string          `json:"queue_name"`
	Type         string          `json:"type"`
	Status       string          `json:"status"`
	Priority     int             `json:"priority"`
	Payload      json.RawMessage `json:"payload"`
	Result       json.RawMessage `json:"result,omitempty"`
	LastError    string          `json:"last_error,omitempty"`
	MaxAttempts  int             `json:"max_attempts"`
	AttemptCount int             `json:"attempt_count"`
}

type CreateJobRequest struct {
	Type           string  `json:"type"`
	Queue          string  `json:"queue,omitempty"`
	Priority       int     `json:"priority,omitempty"`
	Payload        any     `json:"payload,omitempty"`
	IdempotencyKey *string `json:"idempotency_key,omitempty"`
	MaxAttempts    int     `json:"max_attempts,omitempty"`
	TimeoutSeconds int     `json:"timeout_seconds,omitempty"`
}
