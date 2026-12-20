package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/jobs"
	"github.com/hendra/taskflow/internal/retry"
	"github.com/hendra/taskflow/internal/store"
)

type Handler func(ctx context.Context, job jobs.Job) (json.RawMessage, error)

type PermanentError struct{ Err error }

func (e PermanentError) Error() string { return e.Err.Error() }
func (e PermanentError) Unwrap() error { return e.Err }
func Permanent(err error) error        { return PermanentError{Err: err} }

type Runner struct {
	store       *store.Store
	logger      *slog.Logger
	projectID   uuid.UUID
	workerID    uuid.UUID
	queues      []string
	concurrency int
	poll        time.Duration
	lease       time.Duration
	heartbeat   time.Duration

	mu       sync.RWMutex
	handlers map[string]Handler
}

func NewRunner(st *store.Store, logger *slog.Logger, projectID, workerID uuid.UUID, queues []string, concurrency int, poll, lease, heartbeat time.Duration) *Runner {
	if concurrency <= 0 {
		concurrency = 1
	}
	if poll <= 0 {
		poll = 500 * time.Millisecond
	}
	if lease <= 0 {
		lease = 30 * time.Second
	}
	if heartbeat <= 0 {
		heartbeat = 10 * time.Second
	}
	return &Runner{store: st, logger: logger, projectID: projectID, workerID: workerID, queues: queues, concurrency: concurrency, poll: poll, lease: lease, heartbeat: heartbeat, handlers: map[string]Handler{}}
}

func (r *Runner) Register(jobType string, h Handler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[jobType] = h
}

func (r *Runner) Run(ctx context.Context) error {
	sem := make(chan struct{}, r.concurrency)
	var wg sync.WaitGroup
	ticker := time.NewTicker(r.poll)
	defer ticker.Stop()
	r.logger.Info("worker runner started", "worker_id", r.workerID, "queues", r.queues, "concurrency", r.concurrency)
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			r.logger.Info("worker runner stopped")
			return nil
		case <-ticker.C:
			// try to fill slots
		}
	claimLoop:
		for {
			select {
			case <-ctx.Done():
				break claimLoop
			case sem <- struct{}{}:
			default:
				break claimLoop
			}
			claimed, err := r.store.ClaimJob(ctx, store.ClaimParams{ProjectID: r.projectID, WorkerID: r.workerID, Queues: r.queues, LeaseSeconds: int(r.lease.Seconds())})
			if err != nil {
				<-sem
				if ctx.Err() == nil {
					r.logger.Error("claim error", "error", err)
				}
				break
			}
			if claimed == nil {
				<-sem
				break
			}
			wg.Add(1)
			go func(c *store.ClaimedJob) {
				defer wg.Done()
				defer func() { <-sem }()
				r.process(ctx, c)
			}(claimed)
		}
	}
}

func (r *Runner) process(ctx context.Context, claimed *store.ClaimedJob) {
	job := claimed.Job
	log := r.logger.With("job_id", job.ID, "type", job.Type, "attempt", job.AttemptCount)
	log.Info("job started")

	execCtx, cancel := context.WithTimeout(ctx, time.Duration(job.TimeoutSeconds)*time.Second)
	defer cancel()

	hbDone := make(chan struct{})
	go func() {
		t := time.NewTicker(r.heartbeat)
		defer t.Stop()
		for {
			select {
			case <-hbDone:
				return
			case <-t.C:
				_, err := r.store.HeartbeatJob(ctx, store.HeartbeatParams{ProjectID: r.projectID, JobID: job.ID, WorkerID: r.workerID, LeaseToken: claimed.LeaseToken, FencingToken: claimed.Job.FencingToken, LeaseSeconds: int(r.lease.Seconds())})
				if err != nil {
					log.Warn("heartbeat failed", "error", err)
				}
			}
		}
	}()

	r.mu.RLock()
	h := r.handlers[job.Type]
	r.mu.RUnlock()

	var result json.RawMessage
	var runErr error
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				runErr = errors.New("panic: " + string(debug.Stack()))
			}
		}()
		if h == nil {
			runErr = Permanent(errors.New("no handler registered for job type: " + job.Type))
			return
		}
		result, runErr = h(execCtx, job)
	}()
	close(hbDone)

	if runErr == nil {
		if len(result) == 0 {
			result = json.RawMessage(`{"ok":true}`)
		}
		_, err := r.store.CompleteJob(ctx, store.CompleteJobParams{ProjectID: r.projectID, JobID: job.ID, WorkerID: r.workerID, LeaseToken: claimed.LeaseToken, FencingToken: claimed.Job.FencingToken, Result: result})
		if err != nil {
			log.Error("complete failed", "error", err)
			return
		}
		if st, err := r.store.CompleteWorkflowStepByJob(ctx, job.ID, result); err == nil {
			_ = r.store.MarkReadyWorkflowSteps(ctx, st.RunID)
		}
		log.Info("job succeeded")
		return
	}

	retryable := true
	var perm PermanentError
	if errors.As(runErr, &perm) {
		retryable = false
	}
	if errors.Is(execCtx.Err(), context.DeadlineExceeded) {
		retryable = true
	}
	delay := retry.Default().NextDelay(job.AttemptCount)
	_, err := r.store.FailJob(ctx, store.FailJobParams{ProjectID: r.projectID, JobID: job.ID, WorkerID: r.workerID, LeaseToken: claimed.LeaseToken, FencingToken: claimed.Job.FencingToken, Error: runErr.Error(), Retryable: retryable, RetryDelay: delay})
	if err != nil {
		log.Error("fail report failed", "error", err)
		return
	}
	// If dead-lettered, mark workflow step
	updated, _ := r.store.GetJob(ctx, r.projectID, job.ID)
	if updated != nil && updated.Status == jobs.StatusDeadLetter {
		if st, err := r.store.FailWorkflowStepByJob(ctx, job.ID, runErr.Error()); err == nil {
			_ = r.store.MarkReadyWorkflowSteps(ctx, st.RunID)
		}
	}
	log.Warn("job failed", "error", runErr, "retryable", retryable)
}
