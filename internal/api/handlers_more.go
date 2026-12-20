package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/security"
	"github.com/hendra/taskflow/internal/store"
	"github.com/hendra/taskflow/internal/workflows"
)

func (s *Server) handleListWorkflows(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	items, err := s.store.ListWorkflows(r.Context(), projectID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list workflows")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleCreateWorkflow(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	var req struct {
		Name        string               `json:"name"`
		Description string               `json:"description"`
		Definition  workflows.Definition `json:"definition"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	if req.Name == "" {
		writeErr(w, r, 400, "bad_request", "name is required")
		return
	}
	wd, wv, err := s.store.CreateWorkflow(r.Context(), projectID, req.Name, req.Description, req.Definition)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	s.audit(r, "workflow.created", "workflow", wd.ID.String(), map[string]any{"name": wd.Name})
	writeJSON(w, http.StatusCreated, map[string]any{"data": wd, "version": wv})
}

func (s *Server) handleRunWorkflow(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	workflowID, err := parseUUIDParam(r, "workflowID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid workflow id")
		return
	}
	var req struct {
		Input json.RawMessage `json:"input"`
	}
	_ = decodeJSON(r, &req)
	if len(req.Input) == 0 {
		req.Input = json.RawMessage(`{}`)
	}
	run, err := s.store.CreateWorkflowRun(r.Context(), projectID, workflowID, req.Input, actorID(r))
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	// Enqueue ready steps
	s.enqueueReadyWorkflowSteps(r, projectID, run.ID)
	s.audit(r, "workflow.run_started", "workflow_run", run.ID.String(), nil)
	writeJSON(w, http.StatusCreated, map[string]any{"data": run})
}

func (s *Server) enqueueReadyWorkflowSteps(r *http.Request, projectID, runID uuid.UUID) {
	steps, err := s.store.ClaimReadyWorkflowSteps(r.Context(), 100)
	if err != nil {
		return
	}
	for _, st := range steps {
		if st.ProjectID != projectID || st.RunID != runID {
			continue
		}
		s.enqueueWorkflowStep(r, st)
	}
}

func (s *Server) enqueueWorkflowStep(r *http.Request, st store.WorkflowStep) {
	job, err := s.store.CreateJob(r.Context(), store.CreateJobParams{
		ProjectID: st.ProjectID, QueueName: "default", Type: st.JobType, Payload: st.Input,
		MaxAttempts: st.MaxAttempts, TimeoutSeconds: st.TimeoutSeconds, RunAt: time.Now().UTC(),
		CreatedBy: "workflow:" + st.RunID.String(),
	})
	if err != nil {
		return
	}
	_ = s.store.MarkWorkflowStepRunning(r.Context(), st.ID, job.ID)
}

func (s *Server) handleListWorkflowRuns(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	items, err := s.store.ListWorkflowRuns(r.Context(), projectID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list workflow runs")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleGetWorkflowRun(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	runID, err := parseUUIDParam(r, "runID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid run id")
		return
	}
	run, err := s.store.GetWorkflowRun(r.Context(), projectID, runID)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	writeJSON(w, 200, map[string]any{"data": run})
}

func (s *Server) handleListWorkflowSteps(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	runID, err := parseUUIDParam(r, "runID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid run id")
		return
	}
	items, err := s.store.ListWorkflowSteps(r.Context(), projectID, runID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list steps")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleCancelWorkflowRun(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	runID, err := parseUUIDParam(r, "runID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid run id")
		return
	}
	run, err := s.store.CancelWorkflowRun(r.Context(), projectID, runID)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	writeJSON(w, 200, map[string]any{"data": run})
}

func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	items, err := s.store.ListSchedules(r.Context(), projectID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list schedules")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	var req struct {
		Name           string          `json:"name"`
		Description    string          `json:"description"`
		QueueName      string          `json:"queue_name"`
		JobType        string          `json:"job_type"`
		Payload        json.RawMessage `json:"payload"`
		CronExpr       string          `json:"cron_expr"`
		Timezone       string          `json:"timezone"`
		OverlapPolicy  string          `json:"overlap_policy"`
		CatchupPolicy  string          `json:"catchup_policy"`
		MaxAttempts    int             `json:"max_attempts"`
		TimeoutSeconds int             `json:"timeout_seconds"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	if req.Name == "" || req.JobType == "" || req.CronExpr == "" {
		writeErr(w, r, 400, "bad_request", "name, job_type, cron_expr are required")
		return
	}
	if req.QueueName == "" {
		req.QueueName = "default"
	}
	if req.Timezone == "" {
		req.Timezone = "UTC"
	}
	if req.OverlapPolicy == "" {
		req.OverlapPolicy = "skip"
	}
	if req.CatchupPolicy == "" {
		req.CatchupPolicy = "skip_all"
	}
	if req.MaxAttempts <= 0 {
		req.MaxAttempts = 5
	}
	if req.TimeoutSeconds <= 0 {
		req.TimeoutSeconds = 300
	}
	next, err := nextCronTime(req.CronExpr, req.Timezone, time.Now().UTC())
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid cron expression or timezone: "+err.Error())
		return
	}
	sc, err := s.store.CreateSchedule(r.Context(), store.Schedule{ProjectID: projectID, Name: req.Name, Description: req.Description, QueueName: req.QueueName, JobType: req.JobType, Payload: req.Payload, CronExpr: req.CronExpr, Timezone: req.Timezone, Enabled: true, Paused: false, OverlapPolicy: req.OverlapPolicy, CatchupPolicy: req.CatchupPolicy, MaxAttempts: req.MaxAttempts, TimeoutSeconds: req.TimeoutSeconds, NextRunAt: &next, CreatedBy: actorID(r)})
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	s.audit(r, "schedule.created", "schedule", sc.ID.String(), map[string]any{"name": sc.Name})
	writeJSON(w, http.StatusCreated, map[string]any{"data": sc})
}

func (s *Server) handlePatchSchedule(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	id, err := parseUUIDParam(r, "scheduleID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid schedule id")
		return
	}
	var req struct {
		Enabled   *bool   `json:"enabled"`
		Paused    *bool   `json:"paused"`
		CronExpr  *string `json:"cron_expr"`
		Timezone  *string `json:"timezone"`
		QueueName *string `json:"queue_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	var nextRun *time.Time
	if req.CronExpr != nil || req.Timezone != nil {
		cur, err := s.store.GetSchedule(r.Context(), projectID, id)
		if err != nil {
			status, code, msg := mapStoreErr(err)
			writeErr(w, r, status, code, msg)
			return
		}
		cron := cur.CronExpr
		tz := cur.Timezone
		if req.CronExpr != nil {
			cron = *req.CronExpr
		}
		if req.Timezone != nil {
			tz = *req.Timezone
		}
		n, err := nextCronTime(cron, tz, time.Now().UTC())
		if err != nil {
			writeErr(w, r, 400, "bad_request", "invalid cron/timezone")
			return
		}
		nextRun = &n
	}
	sc, err := s.store.UpdateSchedule(r.Context(), projectID, id, req.Enabled, req.Paused, req.CronExpr, req.Timezone, req.QueueName, nextRun)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	writeJSON(w, 200, map[string]any{"data": sc})
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	id, err := parseUUIDParam(r, "scheduleID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid schedule id")
		return
	}
	if err := s.store.DeleteSchedule(r.Context(), projectID, id); err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleListScheduleOccurrences(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	id, err := parseUUIDParam(r, "scheduleID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid schedule id")
		return
	}
	items, err := s.store.ListScheduleOccurrences(r.Context(), projectID, id, 100)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list occurrences")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleListDeadLetters(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	items, err := s.store.ListDeadLetters(r.Context(), projectID, 100)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list dead letters")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleReplayDeadLetter(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	id, err := parseUUIDParam(r, "deadLetterID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid dead letter id")
		return
	}
	j, err := s.store.ReplayDeadLetter(r.Context(), projectID, id)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	s.audit(r, "dead_letter.replayed", "job", j.ID.String(), nil)
	writeJSON(w, 200, map[string]any{"data": j})
}

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	items, err := s.store.ListAuditLogs(r.Context(), projectID, 100)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list audit logs")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	items, err := s.store.ListAPIKeys(r.Context(), projectID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list api keys")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	var req struct {
		Name   string   `json:"name"`
		Role   string   `json:"role"`
		Scopes []string `json:"scopes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	if req.Name == "" || req.Role == "" {
		writeErr(w, r, 400, "bad_request", "name and role required")
		return
	}
	plain, prefix, hash, err := security.NewAPIKey()
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not generate key")
		return
	}
	var createdBy *uuid.UUID
	if u := userFromCtx(r.Context()); u != nil {
		createdBy = &u.ID
	}
	k, err := s.store.CreateAPIKey(r.Context(), projectID, req.Name, prefix, hash, req.Role, req.Scopes, createdBy, nil)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	s.audit(r, "api_key.created", "api_key", k.ID.String(), map[string]any{"name": k.Name})
	writeJSON(w, http.StatusCreated, map[string]any{"data": k, "secret": plain})
}

func (s *Server) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	keyID, err := parseUUIDParam(r, "keyID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid key id")
		return
	}
	if err := s.store.RevokeAPIKey(r.Context(), projectID, keyID); err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	s.audit(r, "api_key.revoked", "api_key", keyID.String(), nil)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleListWorkerCredentials(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	items, err := s.store.ListWorkerCredentials(r.Context(), projectID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list worker credentials")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleCreateWorkerCredential(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	if req.Name == "" {
		req.Name = "worker"
	}
	tok, err := security.RandomToken(32)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not generate credential")
		return
	}
	plain := "tfw_" + tok
	c, err := s.store.CreateWorkerCredential(r.Context(), projectID, req.Name, security.KeyPrefix(plain), security.HashToken(plain))
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	s.audit(r, "worker_credential.created", "worker_credential", c.ID.String(), map[string]any{"name": c.Name})
	writeJSON(w, http.StatusCreated, map[string]any{"data": c, "secret": plain})
}

func (s *Server) handleRevokeWorkerCredential(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	credID, err := parseUUIDParam(r, "credID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid credential id")
		return
	}
	if err := s.store.RevokeWorkerCredential(r.Context(), projectID, credID); err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	s.audit(r, "worker_credential.revoked", "worker_credential", credID.String(), nil)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleListMembers(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	items, err := s.store.ListProjectMembers(r.Context(), projectID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list members")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleAddMember(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	var req struct {
		UserID string `json:"user_id"`
		Role   string `json:"role"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	uid, err := uuid.Parse(req.UserID)
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid user_id")
		return
	}
	if req.Role == "" {
		req.Role = "viewer"
	}
	if err := s.store.AddProjectMember(r.Context(), projectID, uid, req.Role); err != nil {
		writeErr(w, r, 500, "internal_error", "could not add member")
		return
	}
	s.audit(r, "project.member_added", "project_member", uid.String(), map[string]any{"role": req.Role})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleEventsSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, r, 500, "internal_error", "streaming not supported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case t := <-ticker.C:
			_, _ = w.Write([]byte("event: tick\ndata: {\"ts\":\"" + t.UTC().Format(time.RFC3339) + "\"}\n\n"))
			flusher.Flush()
		}
	}
}
