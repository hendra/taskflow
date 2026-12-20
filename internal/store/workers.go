package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Worker struct {
	ID              uuid.UUID       `json:"id"`
	ProjectID       uuid.UUID       `json:"project_id"`
	Name            string          `json:"name"`
	Hostname        string          `json:"hostname"`
	Version         string          `json:"version"`
	Queues          []string        `json:"queues"`
	Capabilities    []string        `json:"capabilities"`
	Concurrency     int             `json:"concurrency"`
	Status          string          `json:"status"`
	LastHeartbeatAt time.Time       `json:"last_heartbeat_at"`
	StartedAt       time.Time       `json:"started_at"`
	Metadata        json.RawMessage `json:"metadata"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

func (s *Store) RegisterWorker(ctx context.Context, projectID uuid.UUID, name, hostname, version string, queues, capabilities []string, concurrency int, metadata json.RawMessage, credID *uuid.UUID) (*Worker, error) {
	if concurrency <= 0 {
		concurrency = 1
	}
	if metadata == nil {
		metadata = json.RawMessage(`{}`)
	}
	if queues == nil {
		queues = []string{}
	}
	if capabilities == nil {
		capabilities = []string{}
	}
	w := &Worker{}
	err := s.Pool.QueryRow(ctx, `INSERT INTO workers (project_id,name,hostname,version,queues,capabilities,concurrency,status,metadata,auth_credential_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,'online',$8,$9)
		RETURNING id,project_id,name,hostname,version,queues,capabilities,concurrency,status,last_heartbeat_at,started_at,metadata,created_at,updated_at`,
		projectID, name, hostname, version, queues, capabilities, concurrency, metadata, credID).
		Scan(&w.ID, &w.ProjectID, &w.Name, &w.Hostname, &w.Version, &w.Queues, &w.Capabilities, &w.Concurrency, &w.Status, &w.LastHeartbeatAt, &w.StartedAt, &w.Metadata, &w.CreatedAt, &w.UpdatedAt)
	return w, err
}

func (s *Store) HeartbeatWorker(ctx context.Context, projectID, workerID uuid.UUID) (*Worker, error) {
	w := &Worker{}
	err := s.Pool.QueryRow(ctx, `UPDATE workers SET last_heartbeat_at=now(), status='online', updated_at=now()
		WHERE id=$1 AND project_id=$2
		RETURNING id,project_id,name,hostname,version,queues,capabilities,concurrency,status,last_heartbeat_at,started_at,metadata,created_at,updated_at`,
		workerID, projectID).
		Scan(&w.ID, &w.ProjectID, &w.Name, &w.Hostname, &w.Version, &w.Queues, &w.Capabilities, &w.Concurrency, &w.Status, &w.LastHeartbeatAt, &w.StartedAt, &w.Metadata, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return w, err
}

func (s *Store) MarkWorkerOffline(ctx context.Context, projectID, workerID uuid.UUID) error {
	_, err := s.Pool.Exec(ctx, `UPDATE workers SET status='offline', updated_at=now() WHERE id=$1 AND project_id=$2`, workerID, projectID)
	return err
}

func (s *Store) ListWorkers(ctx context.Context, projectID uuid.UUID) ([]Worker, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,hostname,version,queues,capabilities,concurrency,status,last_heartbeat_at,started_at,metadata,created_at,updated_at
		FROM workers WHERE project_id=$1 ORDER BY last_heartbeat_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Worker
	for rows.Next() {
		var w Worker
		if err := rows.Scan(&w.ID, &w.ProjectID, &w.Name, &w.Hostname, &w.Version, &w.Queues, &w.Capabilities, &w.Concurrency, &w.Status, &w.LastHeartbeatAt, &w.StartedAt, &w.Metadata, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) MarkStaleWorkersOffline(ctx context.Context, threshold time.Duration) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE workers SET status='offline', updated_at=now() WHERE status!='offline' AND last_heartbeat_at < $1`, time.Now().UTC().Add(-threshold))
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *Store) WorkerStats(ctx context.Context, projectID uuid.UUID) (total, online int, err error) {
	err = s.Pool.QueryRow(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE status='online' AND last_heartbeat_at > now() - interval '60 seconds') FROM workers WHERE project_id=$1`, projectID).Scan(&total, &online)
	return
}
