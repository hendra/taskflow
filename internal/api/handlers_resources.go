package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/jobs"
	"github.com/hendra/taskflow/internal/retry"
	"github.com/hendra/taskflow/internal/store"
)

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	q := r.URL.Query()
	items, total, err := s.store.ListJobs(r.Context(), store.ListJobsParams{
		ProjectID: projectID,
		Queue:     q.Get("queue"),
		Status:    q.Get("status"),
		Type:      q.Get("type"),
		Limit:     parseIntDefault(q.Get("limit"), 50),
		Offset:    parseIntDefault(q.Get("offset"), 0),
	})
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list jobs")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items, "total": total})
}

type createJobRequest struct {
	Type           string          `json:"type"`
	Queue          string          `json:"queue"`
	Priority       int             `json:"priority"`
	Payload        json.RawMessage `json:"payload"`
	Metadata       json.RawMessage `json:"metadata"`
	IdempotencyKey *string         `json:"idempotency_key"`
	DedupeKey      *string         `json:"dedupe_key"`
	MaxAttempts    int             `json:"max_attempts"`
	TimeoutSeconds int             `json:"timeout_seconds"`
	RunAt          *time.Time      `json:"run_at"`
}

func (s *Server) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	var req createJobRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	if req.Type == "" {
		writeErr(w, r, 400, "bad_request", "type is required")
		return
	}
	if req.Queue == "" {
		req.Queue = "default"
	}
	if req.MaxAttempts <= 0 {
		req.MaxAttempts = s.cfg.Limits.DefaultMaxAttempts
	}
	if req.TimeoutSeconds <= 0 {
		req.TimeoutSeconds = int(s.cfg.Limits.DefaultJobTimeout.Seconds())
	}
	if len(req.Payload) == 0 {
		req.Payload = json.RawMessage(`{}`)
	}
	if len(req.Payload) > s.cfg.Limits.MaxJobPayloadBytes {
		writeErr(w, r, 413, "payload_too_large", "job payload too large")
		return
	}
	runAt := time.Now().UTC()
	if req.RunAt != nil {
		runAt = req.RunAt.UTC()
	}
	j, err := s.store.CreateJob(r.Context(), store.CreateJobParams{
		ProjectID: projectID, QueueName: req.Queue, Type: req.Type, Priority: req.Priority, Payload: req.Payload, Metadata: req.Metadata,
		IdempotencyKey: req.IdempotencyKey, DedupeKey: req.DedupeKey, MaxAttempts: req.MaxAttempts, TimeoutSeconds: req.TimeoutSeconds, RunAt: runAt,
		CreatedBy: actorID(r),
	})
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	if s.metrics != nil {
		s.metrics.JobsSubmitted.WithLabelValues(j.QueueName, j.Type).Inc()
	}
	s.audit(r, "job.created", "job", j.ID.String(), map[string]any{"type": j.Type, "queue": j.QueueName})
	writeJSON(w, http.StatusCreated, map[string]any{"data": j})
}

func (s *Server) handleCreateJobsBatch(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	var req struct {
		Jobs []createJobRequest `json:"jobs"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	if len(req.Jobs) == 0 || len(req.Jobs) > 100 {
		writeErr(w, r, 400, "bad_request", "jobs must contain 1-100 items")
		return
	}
	out := make([]*jobs.Job, 0, len(req.Jobs))
	for _, item := range req.Jobs {
		if item.Type == "" {
			writeErr(w, r, 400, "bad_request", "type is required")
			return
		}
		if item.Queue == "" {
			item.Queue = "default"
		}
		if item.MaxAttempts <= 0 {
			item.MaxAttempts = s.cfg.Limits.DefaultMaxAttempts
		}
		if item.TimeoutSeconds <= 0 {
			item.TimeoutSeconds = int(s.cfg.Limits.DefaultJobTimeout.Seconds())
		}
		if len(item.Payload) == 0 {
			item.Payload = json.RawMessage(`{}`)
		}
		if len(item.Payload) > s.cfg.Limits.MaxJobPayloadBytes {
			writeErr(w, r, 413, "payload_too_large", "job payload too large")
			return
		}
		runAt := time.Now().UTC()
		if item.RunAt != nil {
			runAt = item.RunAt.UTC()
		}
		j, err := s.store.CreateJob(r.Context(), store.CreateJobParams{
			ProjectID: projectID, QueueName: item.Queue, Type: item.Type, Priority: item.Priority, Payload: item.Payload, Metadata: item.Metadata,
			IdempotencyKey: item.IdempotencyKey, DedupeKey: item.DedupeKey, MaxAttempts: item.MaxAttempts, TimeoutSeconds: item.TimeoutSeconds, RunAt: runAt, CreatedBy: actorID(r),
		})
		if err != nil {
			status, code, msg := mapStoreErr(err)
			writeErr(w, r, status, code, msg)
			return
		}
		out = append(out, j)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": out})
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	jobID, err := parseUUIDParam(r, "jobID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid job id")
		return
	}
	j, err := s.store.GetJob(r.Context(), projectID, jobID)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	writeJSON(w, 200, map[string]any{"data": j})
}

func (s *Server) handleListJobAttempts(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	jobID, err := parseUUIDParam(r, "jobID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid job id")
		return
	}
	items, err := s.store.ListJobAttempts(r.Context(), projectID, jobID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list attempts")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleRetryJob(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	jobID, err := parseUUIDParam(r, "jobID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid job id")
		return
	}
	j, err := s.store.RetryJob(r.Context(), projectID, jobID)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	s.audit(r, "job.retried", "job", jobID.String(), nil)
	writeJSON(w, 200, map[string]any{"data": j})
}

func (s *Server) handleCancelJob(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	jobID, err := parseUUIDParam(r, "jobID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid job id")
		return
	}
	j, err := s.store.CancelJob(r.Context(), projectID, jobID)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	s.audit(r, "job.cancelled", "job", jobID.String(), nil)
	writeJSON(w, 200, map[string]any{"data": j})
}

func (s *Server) handleListQueues(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	items, err := s.store.ListQueues(r.Context(), projectID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list queues")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

func (s *Server) handleCreateQueue(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	var req struct {
		Name           string `json:"name"`
		Description    string `json:"description"`
		MaxConcurrency int    `json:"max_concurrency"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	if req.Name == "" {
		writeErr(w, r, 400, "bad_request", "name is required")
		return
	}
	q, err := s.store.CreateQueue(r.Context(), projectID, req.Name, req.Description, req.MaxConcurrency)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	s.audit(r, "queue.created", "queue", q.ID.String(), map[string]any{"name": q.Name})
	writeJSON(w, http.StatusCreated, map[string]any{"data": q})
}

func (s *Server) handlePauseQueue(w http.ResponseWriter, r *http.Request) {
	s.setQueuePaused(w, r, true)
}
func (s *Server) handleResumeQueue(w http.ResponseWriter, r *http.Request) {
	s.setQueuePaused(w, r, false)
}
func (s *Server) setQueuePaused(w http.ResponseWriter, r *http.Request, paused bool) {
	projectID, _ := projectIDFromCtx(r.Context())
	queueID, err := parseUUIDParam(r, "queueID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid queue id")
		return
	}
	q, err := s.store.SetQueuePaused(r.Context(), projectID, queueID, paused)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	action := "queue.resumed"
	if paused {
		action = "queue.paused"
	}
	s.audit(r, action, "queue", q.ID.String(), nil)
	writeJSON(w, 200, map[string]any{"data": q})
}

func (s *Server) handleListWorkers(w http.ResponseWriter, r *http.Request) {
	projectID, _ := projectIDFromCtx(r.Context())
	items, err := s.store.ListWorkers(r.Context(), projectID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not list workers")
		return
	}
	writeJSON(w, 200, map[string]any{"data": items})
}

// --- Worker API ---

type workerRegisterRequest struct {
	Name         string          `json:"name"`
	Hostname     string          `json:"hostname"`
	Version      string          `json:"version"`
	Queues       []string        `json:"queues"`
	Capabilities []string        `json:"capabilities"`
	Concurrency  int             `json:"concurrency"`
	Metadata     json.RawMessage `json:"metadata"`
}

func (s *Server) handleWorkerRegister(w http.ResponseWriter, r *http.Request) {
	cred, _ := r.Context().Value(ctxWorkerCredKey).(*store.WorkerCredential)
	var req workerRegisterRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	if req.Name == "" {
		req.Name = "worker"
	}
	if len(req.Queues) == 0 {
		req.Queues = []string{"default"}
	}
	if req.Capabilities == nil {
		req.Capabilities = []string{}
	}
	wk, err := s.store.RegisterWorker(r.Context(), cred.ProjectID, req.Name, req.Hostname, req.Version, req.Queues, req.Capabilities, req.Concurrency, req.Metadata, &cred.ID)
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not register worker")
		return
	}
	s.audit(r, "worker.registered", "worker", wk.ID.String(), map[string]any{"name": wk.Name})
	writeJSON(w, http.StatusCreated, map[string]any{"data": wk})
}

func (s *Server) handleWorkerHeartbeat(w http.ResponseWriter, r *http.Request) {
	cred, _ := r.Context().Value(ctxWorkerCredKey).(*store.WorkerCredential)
	var req struct {
		WorkerID string `json:"worker_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	workerID, err := uuid.Parse(req.WorkerID)
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid worker_id")
		return
	}
	wk, err := s.store.HeartbeatWorker(r.Context(), cred.ProjectID, workerID)
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	if s.metrics != nil {
		s.metrics.WorkerHeartbeats.WithLabelValues(wk.ID.String()).Inc()
	}
	writeJSON(w, 200, map[string]any{"data": wk})
}

func (s *Server) handleWorkerClaim(w http.ResponseWriter, r *http.Request) {
	cred, _ := r.Context().Value(ctxWorkerCredKey).(*store.WorkerCredential)
	var req struct {
		WorkerID     string   `json:"worker_id"`
		Queues       []string `json:"queues"`
		LeaseSeconds int      `json:"lease_seconds"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	workerID, err := uuid.Parse(req.WorkerID)
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid worker_id")
		return
	}
	claimed, err := s.store.ClaimJob(r.Context(), store.ClaimParams{ProjectID: cred.ProjectID, WorkerID: workerID, Queues: req.Queues, LeaseSeconds: req.LeaseSeconds})
	if err != nil {
		writeErr(w, r, 500, "internal_error", "could not claim job")
		return
	}
	if claimed == nil {
		writeJSON(w, 200, map[string]any{"data": nil})
		return
	}
	writeJSON(w, 200, map[string]any{"data": claimed})
}

func (s *Server) handleWorkerJobHeartbeat(w http.ResponseWriter, r *http.Request) {
	cred, _ := r.Context().Value(ctxWorkerCredKey).(*store.WorkerCredential)
	jobID, err := parseUUIDParam(r, "jobID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid job id")
		return
	}
	var req struct {
		WorkerID     string `json:"worker_id"`
		LeaseToken   string `json:"lease_token"`
		FencingToken int64  `json:"fencing_token"`
		LeaseSeconds int    `json:"lease_seconds"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	workerID, err := uuid.Parse(req.WorkerID)
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid worker_id")
		return
	}
	leaseToken, err := uuid.Parse(req.LeaseToken)
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid lease_token")
		return
	}
	j, err := s.store.HeartbeatJob(r.Context(), store.HeartbeatParams{ProjectID: cred.ProjectID, JobID: jobID, WorkerID: workerID, LeaseToken: leaseToken, FencingToken: req.FencingToken, LeaseSeconds: req.LeaseSeconds})
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	writeJSON(w, 200, map[string]any{"data": j})
}

func (s *Server) handleWorkerJobComplete(w http.ResponseWriter, r *http.Request) {
	cred, _ := r.Context().Value(ctxWorkerCredKey).(*store.WorkerCredential)
	jobID, err := parseUUIDParam(r, "jobID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid job id")
		return
	}
	var req struct {
		WorkerID     string          `json:"worker_id"`
		LeaseToken   string          `json:"lease_token"`
		FencingToken int64           `json:"fencing_token"`
		Result       json.RawMessage `json:"result"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	workerID, err := uuid.Parse(req.WorkerID)
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid worker_id")
		return
	}
	leaseToken, err := uuid.Parse(req.LeaseToken)
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid lease_token")
		return
	}
	j, err := s.store.CompleteJob(r.Context(), store.CompleteJobParams{ProjectID: cred.ProjectID, JobID: jobID, WorkerID: workerID, LeaseToken: leaseToken, FencingToken: req.FencingToken, Result: req.Result})
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	if s.metrics != nil {
		s.metrics.JobsCompleted.WithLabelValues(j.QueueName, j.Type).Inc()
	}
	// workflow step hook
	if st, err := s.store.CompleteWorkflowStepByJob(r.Context(), jobID, req.Result); err == nil {
		_ = s.store.MarkReadyWorkflowSteps(r.Context(), st.RunID)
		s.enqueueReadyWorkflowSteps(r, st.ProjectID, st.RunID)
	}
	writeJSON(w, 200, map[string]any{"data": j})
}

func (s *Server) handleWorkerJobFail(w http.ResponseWriter, r *http.Request) {
	cred, _ := r.Context().Value(ctxWorkerCredKey).(*store.WorkerCredential)
	jobID, err := parseUUIDParam(r, "jobID")
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid job id")
		return
	}
	var req struct {
		WorkerID     string `json:"worker_id"`
		LeaseToken   string `json:"lease_token"`
		FencingToken int64  `json:"fencing_token"`
		Error        string `json:"error"`
		Retryable    bool   `json:"retryable"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, 400, "bad_request", "invalid json")
		return
	}
	workerID, err := uuid.Parse(req.WorkerID)
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid worker_id")
		return
	}
	leaseToken, err := uuid.Parse(req.LeaseToken)
	if err != nil {
		writeErr(w, r, 400, "bad_request", "invalid lease_token")
		return
	}
	// compute retry delay
	j0, _ := s.store.GetJob(r.Context(), cred.ProjectID, jobID)
	delay := retry.Default().NextDelay(1)
	if j0 != nil {
		delay = retry.Default().NextDelay(j0.AttemptCount)
	}
	j, err := s.store.FailJob(r.Context(), store.FailJobParams{ProjectID: cred.ProjectID, JobID: jobID, WorkerID: workerID, LeaseToken: leaseToken, FencingToken: req.FencingToken, Error: req.Error, Retryable: req.Retryable, RetryDelay: delay})
	if err != nil {
		status, code, msg := mapStoreErr(err)
		writeErr(w, r, status, code, msg)
		return
	}
	if s.metrics != nil {
		s.metrics.JobsFailed.WithLabelValues(j.QueueName, j.Type).Inc()
		if j.Status == jobs.StatusRetryScheduled {
			s.metrics.JobRetries.WithLabelValues(j.QueueName, j.Type).Inc()
		}
	}
	if j.Status == jobs.StatusDeadLetter {
		if st, err := s.store.FailWorkflowStepByJob(r.Context(), jobID, req.Error); err == nil {
			_ = s.store.MarkReadyWorkflowSteps(r.Context(), st.RunID)
		}
	}
	writeJSON(w, 200, map[string]any{"data": j})
}

func actorID(r *http.Request) string {
	if u := userFromCtx(r.Context()); u != nil {
		return u.ID.String()
	}
	return ""
}
