package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/workflows"
	"github.com/jackc/pgx/v5"
)

type WorkflowDefinition struct {
	ID          uuid.UUID `json:"id"`
	ProjectID   uuid.UUID `json:"project_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type WorkflowVersion struct {
	ID         uuid.UUID            `json:"id"`
	WorkflowID uuid.UUID            `json:"workflow_id"`
	ProjectID  uuid.UUID            `json:"project_id"`
	Version    int                  `json:"version"`
	Definition workflows.Definition `json:"definition"`
	CreatedAt  time.Time            `json:"created_at"`
}

type WorkflowRun struct {
	ID                uuid.UUID       `json:"id"`
	WorkflowID        uuid.UUID       `json:"workflow_id"`
	WorkflowVersionID uuid.UUID       `json:"workflow_version_id"`
	ProjectID         uuid.UUID       `json:"project_id"`
	Status            string          `json:"status"`
	Input             json.RawMessage `json:"input"`
	Output            json.RawMessage `json:"output,omitempty"`
	Error             string          `json:"error,omitempty"`
	TriggeredBy       string          `json:"triggered_by"`
	StartedAt         *time.Time      `json:"started_at,omitempty"`
	CompletedAt       *time.Time      `json:"completed_at,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type WorkflowStep struct {
	ID             uuid.UUID       `json:"id"`
	RunID          uuid.UUID       `json:"run_id"`
	ProjectID      uuid.UUID       `json:"project_id"`
	StepKey        string          `json:"step_key"`
	Name           string          `json:"name"`
	Status         string          `json:"status"`
	DependsOn      []string        `json:"depends_on"`
	JobType        string          `json:"job_type"`
	Input          json.RawMessage `json:"input"`
	Output         json.RawMessage `json:"output,omitempty"`
	Error          string          `json:"error,omitempty"`
	AttemptCount   int             `json:"attempt_count"`
	MaxAttempts    int             `json:"max_attempts"`
	TimeoutSeconds int             `json:"timeout_seconds"`
	RunAfter       time.Time       `json:"run_after"`
	JobID          *uuid.UUID      `json:"job_id,omitempty"`
	StartedAt      *time.Time      `json:"started_at,omitempty"`
	CompletedAt    *time.Time      `json:"completed_at,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

func (s *Store) CreateWorkflow(ctx context.Context, projectID uuid.UUID, name, description string, def workflows.Definition) (*WorkflowDefinition, *WorkflowVersion, error) {
	if err := workflows.Validate(def); err != nil {
		return nil, nil, err
	}
	defJSON, err := json.Marshal(def)
	if err != nil {
		return nil, nil, err
	}
	var wd WorkflowDefinition
	var wv WorkflowVersion
	err = s.WithTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO workflow_definitions (project_id,name,description) VALUES ($1,$2,$3)
			RETURNING id,project_id,name,description,created_at,updated_at`, projectID, name, description).
			Scan(&wd.ID, &wd.ProjectID, &wd.Name, &wd.Description, &wd.CreatedAt, &wd.UpdatedAt); err != nil {
			if isUniqueViolation(err) {
				return ErrConflict
			}
			return err
		}
		var defBytes []byte
		if err := tx.QueryRow(ctx, `INSERT INTO workflow_versions (workflow_id,project_id,version,definition) VALUES ($1,$2,1,$3)
			RETURNING id,workflow_id,project_id,version,definition,created_at`, wd.ID, projectID, defJSON).
			Scan(&wv.ID, &wv.WorkflowID, &wv.ProjectID, &wv.Version, &defBytes, &wv.CreatedAt); err != nil {
			return err
		}
		return json.Unmarshal(defBytes, &wv.Definition)
	})
	if err != nil {
		return nil, nil, err
	}
	return &wd, &wv, nil
}

func (s *Store) ListWorkflows(ctx context.Context, projectID uuid.UUID) ([]WorkflowDefinition, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,description,created_at,updated_at FROM workflow_definitions WHERE project_id=$1 ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkflowDefinition
	for rows.Next() {
		var w WorkflowDefinition
		if err := rows.Scan(&w.ID, &w.ProjectID, &w.Name, &w.Description, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) GetLatestWorkflowVersion(ctx context.Context, projectID, workflowID uuid.UUID) (*WorkflowVersion, error) {
	wv := &WorkflowVersion{}
	var defBytes []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,workflow_id,project_id,version,definition,created_at FROM workflow_versions WHERE project_id=$1 AND workflow_id=$2 ORDER BY version DESC LIMIT 1`, projectID, workflowID).
		Scan(&wv.ID, &wv.WorkflowID, &wv.ProjectID, &wv.Version, &defBytes, &wv.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(defBytes, &wv.Definition); err != nil {
		return nil, err
	}
	return wv, nil
}

func (s *Store) CreateWorkflowRun(ctx context.Context, projectID, workflowID uuid.UUID, input json.RawMessage, triggeredBy string) (*WorkflowRun, error) {
	if input == nil {
		input = json.RawMessage(`{}`)
	}
	wv, err := s.GetLatestWorkflowVersion(ctx, projectID, workflowID)
	if err != nil {
		return nil, err
	}
	run := &WorkflowRun{}
	err = s.WithTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO workflow_runs (workflow_id,workflow_version_id,project_id,status,input,triggered_by,started_at)
			VALUES ($1,$2,$3,'running',$4,$5,now())
			RETURNING id,workflow_id,workflow_version_id,project_id,status,input,output,error,triggered_by,started_at,completed_at,created_at,updated_at`,
			workflowID, wv.ID, projectID, input, triggeredBy).
			Scan(&run.ID, &run.WorkflowID, &run.WorkflowVersionID, &run.ProjectID, &run.Status, &run.Input, &run.Output, &run.Error, &run.TriggeredBy, &run.StartedAt, &run.CompletedAt, &run.CreatedAt, &run.UpdatedAt); err != nil {
			return err
		}
		rootKeys := map[string]bool{}
		for _, k := range workflows.Roots(wv.Definition) {
			rootKeys[k] = true
		}
		for _, step := range wv.Definition.Steps {
			status := "pending"
			if rootKeys[step.Key] {
				status = "ready"
			}
			maxAttempts := step.MaxAttempts
			if maxAttempts <= 0 {
				maxAttempts = 1
			}
			timeout := step.TimeoutSeconds
			if timeout <= 0 {
				timeout = 300
			}
			deps := step.DependsOn
			if deps == nil {
				deps = []string{}
			}
			_, err := tx.Exec(ctx, `INSERT INTO workflow_steps (run_id,project_id,step_key,name,status,depends_on,job_type,input,max_attempts,timeout_seconds)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
				run.ID, projectID, step.Key, step.Name, status, deps, step.JobType, input, maxAttempts, timeout)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Store) ListWorkflowRuns(ctx context.Context, projectID uuid.UUID) ([]WorkflowRun, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,workflow_id,workflow_version_id,project_id,status,input,output,error,triggered_by,started_at,completed_at,created_at,updated_at
		FROM workflow_runs WHERE project_id=$1 ORDER BY created_at DESC LIMIT 200`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkflowRun
	for rows.Next() {
		var r WorkflowRun
		if err := rows.Scan(&r.ID, &r.WorkflowID, &r.WorkflowVersionID, &r.ProjectID, &r.Status, &r.Input, &r.Output, &r.Error, &r.TriggeredBy, &r.StartedAt, &r.CompletedAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetWorkflowRun(ctx context.Context, projectID, runID uuid.UUID) (*WorkflowRun, error) {
	r := &WorkflowRun{}
	err := s.Pool.QueryRow(ctx, `SELECT id,workflow_id,workflow_version_id,project_id,status,input,output,error,triggered_by,started_at,completed_at,created_at,updated_at
		FROM workflow_runs WHERE project_id=$1 AND id=$2`, projectID, runID).
		Scan(&r.ID, &r.WorkflowID, &r.WorkflowVersionID, &r.ProjectID, &r.Status, &r.Input, &r.Output, &r.Error, &r.TriggeredBy, &r.StartedAt, &r.CompletedAt, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

func (s *Store) ListWorkflowSteps(ctx context.Context, projectID, runID uuid.UUID) ([]WorkflowStep, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,run_id,project_id,step_key,name,status,depends_on,job_type,input,output,error,attempt_count,max_attempts,timeout_seconds,run_after,job_id,started_at,completed_at,created_at,updated_at
		FROM workflow_steps WHERE project_id=$1 AND run_id=$2 ORDER BY created_at ASC`, projectID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkflowStep
	for rows.Next() {
		var st WorkflowStep
		if err := rows.Scan(&st.ID, &st.RunID, &st.ProjectID, &st.StepKey, &st.Name, &st.Status, &st.DependsOn, &st.JobType, &st.Input, &st.Output, &st.Error, &st.AttemptCount, &st.MaxAttempts, &st.TimeoutSeconds, &st.RunAfter, &st.JobID, &st.StartedAt, &st.CompletedAt, &st.CreatedAt, &st.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) CancelWorkflowRun(ctx context.Context, projectID, runID uuid.UUID) (*WorkflowRun, error) {
	r := &WorkflowRun{}
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE workflow_runs SET status='cancelled', completed_at=now(), updated_at=now() WHERE project_id=$1 AND id=$2 AND status IN ('pending','running')
			RETURNING id,workflow_id,workflow_version_id,project_id,status,input,output,error,triggered_by,started_at,completed_at,created_at,updated_at`, projectID, runID).
			Scan(&r.ID, &r.WorkflowID, &r.WorkflowVersionID, &r.ProjectID, &r.Status, &r.Input, &r.Output, &r.Error, &r.TriggeredBy, &r.StartedAt, &r.CompletedAt, &r.CreatedAt, &r.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			// maybe already terminal
			return tx.QueryRow(ctx, `SELECT id,workflow_id,workflow_version_id,project_id,status,input,output,error,triggered_by,started_at,completed_at,created_at,updated_at FROM workflow_runs WHERE project_id=$1 AND id=$2`, projectID, runID).
				Scan(&r.ID, &r.WorkflowID, &r.WorkflowVersionID, &r.ProjectID, &r.Status, &r.Input, &r.Output, &r.Error, &r.TriggeredBy, &r.StartedAt, &r.CompletedAt, &r.CreatedAt, &r.UpdatedAt)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE workflow_steps SET status='cancelled', completed_at=now(), updated_at=now() WHERE run_id=$1 AND status IN ('pending','ready','running')`, runID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// MarkReadyWorkflowSteps promotes pending steps whose deps are all succeeded.
func (s *Store) MarkReadyWorkflowSteps(ctx context.Context, runID uuid.UUID) error {
	return s.WithTx(ctx, func(tx pgx.Tx) error {
		// load all steps for run
		rows, err := tx.Query(ctx, `SELECT step_key, status, depends_on FROM workflow_steps WHERE run_id=$1 FOR UPDATE`, runID)
		if err != nil {
			return err
		}
		type st struct {
			key, status string
			deps        []string
		}
		var steps []st
		statusByKey := map[string]string{}
		for rows.Next() {
			var x st
			if err := rows.Scan(&x.key, &x.status, &x.deps); err != nil {
				rows.Close()
				return err
			}
			steps = append(steps, x)
			statusByKey[x.key] = x.status
		}
		rows.Close()
		for _, step := range steps {
			if step.status != "pending" {
				continue
			}
			ok := true
			for _, dep := range step.deps {
				if statusByKey[dep] != "succeeded" {
					ok = false
					break
				}
			}
			if ok {
				if _, err := tx.Exec(ctx, `UPDATE workflow_steps SET status='ready', updated_at=now() WHERE run_id=$1 AND step_key=$2 AND status='pending'`, runID, step.key); err != nil {
					return err
				}
			}
		}
		// if any failed/cancelled step exists, fail run (simple fail-fast)
		var failed, cancelled, pending, ready, running, succeeded int
		err = tx.QueryRow(ctx, `SELECT
			COUNT(*) FILTER (WHERE status='failed'),
			COUNT(*) FILTER (WHERE status='cancelled'),
			COUNT(*) FILTER (WHERE status='pending'),
			COUNT(*) FILTER (WHERE status='ready'),
			COUNT(*) FILTER (WHERE status='running'),
			COUNT(*) FILTER (WHERE status='succeeded')
			FROM workflow_steps WHERE run_id=$1`, runID).Scan(&failed, &cancelled, &pending, &ready, &running, &succeeded)
		if err != nil {
			return err
		}
		if failed > 0 {
			_, err = tx.Exec(ctx, `UPDATE workflow_runs SET status='failed', error='one or more steps failed', completed_at=now(), updated_at=now() WHERE id=$1 AND status='running'`, runID)
			return err
		}
		if cancelled > 0 && pending == 0 && ready == 0 && running == 0 {
			_, err = tx.Exec(ctx, `UPDATE workflow_runs SET status='cancelled', completed_at=now(), updated_at=now() WHERE id=$1 AND status IN ('running','pending')`, runID)
			return err
		}
		if pending == 0 && ready == 0 && running == 0 && failed == 0 {
			_, err = tx.Exec(ctx, `UPDATE workflow_runs SET status='succeeded', completed_at=now(), updated_at=now() WHERE id=$1 AND status='running'`, runID)
			return err
		}
		return nil
	})
}

func (s *Store) ClaimReadyWorkflowSteps(ctx context.Context, limit int) ([]WorkflowStep, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,run_id,project_id,step_key,name,status,depends_on,job_type,input,output,error,attempt_count,max_attempts,timeout_seconds,run_after,job_id,started_at,completed_at,created_at,updated_at
		FROM workflow_steps WHERE status='ready' AND run_after <= now() ORDER BY created_at ASC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkflowStep
	for rows.Next() {
		var st WorkflowStep
		if err := rows.Scan(&st.ID, &st.RunID, &st.ProjectID, &st.StepKey, &st.Name, &st.Status, &st.DependsOn, &st.JobType, &st.Input, &st.Output, &st.Error, &st.AttemptCount, &st.MaxAttempts, &st.TimeoutSeconds, &st.RunAfter, &st.JobID, &st.StartedAt, &st.CompletedAt, &st.CreatedAt, &st.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) MarkWorkflowStepRunning(ctx context.Context, stepID uuid.UUID, jobID uuid.UUID) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE workflow_steps SET status='running', job_id=$2, started_at=now(), attempt_count=attempt_count+1, updated_at=now() WHERE id=$1 AND status='ready'`, stepID, jobID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

func (s *Store) CompleteWorkflowStepByJob(ctx context.Context, jobID uuid.UUID, result json.RawMessage) (*WorkflowStep, error) {
	st := &WorkflowStep{}
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE workflow_steps SET status='succeeded', output=$2, completed_at=now(), updated_at=now() WHERE job_id=$1 AND status='running'
			RETURNING id,run_id,project_id,step_key,name,status,depends_on,job_type,input,output,error,attempt_count,max_attempts,timeout_seconds,run_after,job_id,started_at,completed_at,created_at,updated_at`, jobID, result).
			Scan(&st.ID, &st.RunID, &st.ProjectID, &st.StepKey, &st.Name, &st.Status, &st.DependsOn, &st.JobType, &st.Input, &st.Output, &st.Error, &st.AttemptCount, &st.MaxAttempts, &st.TimeoutSeconds, &st.RunAfter, &st.JobID, &st.StartedAt, &st.CompletedAt, &st.CreatedAt, &st.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return st, nil
}

func (s *Store) FailWorkflowStepByJob(ctx context.Context, jobID uuid.UUID, errMsg string) (*WorkflowStep, error) {
	st := &WorkflowStep{}
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE workflow_steps SET status='failed', error=$2, completed_at=now(), updated_at=now() WHERE job_id=$1 AND status='running'
			RETURNING id,run_id,project_id,step_key,name,status,depends_on,job_type,input,output,error,attempt_count,max_attempts,timeout_seconds,run_after,job_id,started_at,completed_at,created_at,updated_at`, jobID, errMsg).
			Scan(&st.ID, &st.RunID, &st.ProjectID, &st.StepKey, &st.Name, &st.Status, &st.DependsOn, &st.JobType, &st.Input, &st.Output, &st.Error, &st.AttemptCount, &st.MaxAttempts, &st.TimeoutSeconds, &st.RunAfter, &st.JobID, &st.StartedAt, &st.CompletedAt, &st.CreatedAt, &st.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return st, nil
}
