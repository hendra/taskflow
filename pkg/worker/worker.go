package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime/debug"
	"sync"
	"time"
)

type Job struct {
	ID             string          `json:"id"`
	ProjectID      string          `json:"project_id"`
	QueueName      string          `json:"queue_name"`
	Type           string          `json:"type"`
	Status         string          `json:"status"`
	Payload        json.RawMessage `json:"payload"`
	AttemptCount   int             `json:"attempt_count"`
	MaxAttempts    int             `json:"max_attempts"`
	TimeoutSeconds int             `json:"timeout_seconds"`
	FencingToken   int64           `json:"fencing_token"`
}

type Handler func(ctx context.Context, job Job) (json.RawMessage, error)

type PermanentError struct{ Err error }

func (e PermanentError) Error() string { return e.Err.Error() }
func Permanent(err error) error        { return PermanentError{Err: err} }

type Worker struct {
	BaseURL      string
	WorkerToken  string
	WorkerID     string
	Queues       []string
	Concurrency  int
	PollInterval time.Duration
	LeaseSeconds int
	HTTPClient   *http.Client

	mu       sync.RWMutex
	handlers map[string]Handler
}

func New(baseURL, workerToken string) *Worker {
	return &Worker{BaseURL: baseURL, WorkerToken: workerToken, Queues: []string{"default"}, Concurrency: 5, PollInterval: 500 * time.Millisecond, LeaseSeconds: 30, HTTPClient: &http.Client{Timeout: 30 * time.Second}, handlers: map[string]Handler{}}
}

func (w *Worker) Register(jobType string, h Handler) {
	w.mu.Lock()
	w.handlers[jobType] = h
	w.mu.Unlock()
}

func (w *Worker) do(ctx context.Context, method, path string, body any, out any) error {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, w.BaseURL+path, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+w.WorkerToken)
	res, err := w.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(res.Body)
		return fmt.Errorf("%s %s: %d: %s", method, path, res.StatusCode, string(b))
	}
	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}

func (w *Worker) Start(ctx context.Context) error {
	// register
	var reg struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := w.do(ctx, http.MethodPost, "/api/v1/worker/register", map[string]any{"name": "go-sdk-worker", "queues": w.Queues, "concurrency": w.Concurrency}, &reg); err != nil {
		return err
	}
	w.WorkerID = reg.Data.ID
	sem := make(chan struct{}, w.Concurrency)
	var wg sync.WaitGroup
	ticker := time.NewTicker(w.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return nil
		case <-ticker.C:
		}
		for {
			select {
			case sem <- struct{}{}:
			default:
				goto doneClaim
			}
			var claim struct {
				Data *struct {
					Job        Job    `json:"job"`
					LeaseToken string `json:"lease_token"`
				} `json:"data"`
			}
			err := w.do(ctx, http.MethodPost, "/api/v1/worker/jobs/claim", map[string]any{"worker_id": w.WorkerID, "queues": w.Queues, "lease_seconds": w.LeaseSeconds}, &claim)
			if err != nil || claim.Data == nil {
				<-sem
				break
			}
			wg.Add(1)
			go func(job Job, leaseToken string) {
				defer wg.Done()
				defer func() { <-sem }()
				w.process(ctx, job, leaseToken)
			}(claim.Data.Job, claim.Data.LeaseToken)
		}
	doneClaim:
	}
}

func (w *Worker) process(ctx context.Context, job Job, leaseToken string) {
	w.mu.RLock()
	h := w.handlers[job.Type]
	w.mu.RUnlock()
	execCtx, cancel := context.WithTimeout(ctx, time.Duration(job.TimeoutSeconds)*time.Second)
	defer cancel()
	var result json.RawMessage
	var runErr error
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				runErr = fmt.Errorf("panic: %s", debug.Stack())
			}
		}()
		if h == nil {
			runErr = Permanent(errors.New("no handler for " + job.Type))
			return
		}
		result, runErr = h(execCtx, job)
	}()
	if runErr == nil {
		if len(result) == 0 {
			result = json.RawMessage(`{"ok":true}`)
		}
		_ = w.do(ctx, http.MethodPost, "/api/v1/worker/jobs/"+job.ID+"/complete", map[string]any{"worker_id": w.WorkerID, "lease_token": leaseToken, "fencing_token": job.FencingToken, "result": json.RawMessage(result)}, nil)
		return
	}
	retryable := true
	var perm PermanentError
	if errors.As(runErr, &perm) {
		retryable = false
	}
	_ = w.do(ctx, http.MethodPost, "/api/v1/worker/jobs/"+job.ID+"/fail", map[string]any{"worker_id": w.WorkerID, "lease_token": leaseToken, "fencing_token": job.FencingToken, "error": runErr.Error(), "retryable": retryable}, nil)
}
