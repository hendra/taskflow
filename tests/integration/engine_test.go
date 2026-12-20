package integration

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/database"
	"github.com/hendra/taskflow/internal/jobs"
	"github.com/hendra/taskflow/internal/observability"
	"github.com/hendra/taskflow/internal/store"
	"github.com/hendra/taskflow/internal/workflows"
)

func testStore(t *testing.T) (*store.Store, context.Context, uuid.UUID) {
	t.Helper()
	if os.Getenv("TASKFLOW_INTEGRATION_TESTS") != "1" {
		t.Skip("set TASKFLOW_INTEGRATION_TESTS=1")
	}
	dbURL := os.Getenv("TASKFLOW_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TASKFLOW_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db, err := database.Connect(ctx, dbURL, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	logger := observability.NewLogger("error", "text")
	if err := db.Migrate(ctx, logger); err != nil {
		t.Fatal(err)
	}
	st := store.New(db.Pool)
	p, err := st.CreateProject(ctx, "itest", "itest-"+uuid.New().String()[:8], "", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.EnsureDefaultQueue(ctx, p.ID)
	return st, ctx, p.ID
}

func mustJob(t *testing.T, j *jobs.Job, err error) *jobs.Job {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return j
}
func mustClaim(t *testing.T, c *store.ClaimedJob, err error) *store.ClaimedJob {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAtomicConcurrentClaim(t *testing.T) {
	st, ctx, pid := testStore(t)
	for i := 0; i < 20; i++ {
		_, err := st.CreateJob(ctx, store.CreateJobParams{ProjectID: pid, QueueName: "default", Type: "echo", Payload: json.RawMessage(`{}`), MaxAttempts: 3, TimeoutSeconds: 30, RunAt: time.Now().UTC()})
		if err != nil {
			t.Fatal(err)
		}
	}
	workers := make([]*store.Worker, 5)
	for i := range workers {
		w, err := st.RegisterWorker(ctx, pid, "w", "h", "v", []string{"default"}, nil, 1, json.RawMessage(`{}`), nil)
		if err != nil {
			t.Fatal(err)
		}
		workers[i] = w
	}
	var mu sync.Mutex
	seen := map[uuid.UUID]bool{}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			w := workers[i%len(workers)]
			for {
				c, err := st.ClaimJob(ctx, store.ClaimParams{ProjectID: pid, WorkerID: w.ID, Queues: []string{"default"}, LeaseSeconds: 30})
				if err != nil {
					t.Error(err)
					return
				}
				if c == nil {
					return
				}
				mu.Lock()
				if seen[c.Job.ID] {
					t.Errorf("duplicate claim: %s", c.Job.ID)
				}
				seen[c.Job.ID] = true
				mu.Unlock()
				_, err = st.CompleteJob(ctx, store.CompleteJobParams{ProjectID: pid, JobID: c.Job.ID, WorkerID: w.ID, LeaseToken: c.LeaseToken, FencingToken: c.Job.FencingToken, Result: json.RawMessage(`{"ok":true}`)})
				if err != nil {
					t.Error(err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
	if len(seen) != 20 {
		t.Fatalf("claimed %d jobs, want 20", len(seen))
	}
}

func TestLeaseFencingRejectsStaleWorker(t *testing.T) {
	st, ctx, pid := testStore(t)
	j, err := st.CreateJob(ctx, store.CreateJobParams{ProjectID: pid, QueueName: "default", Type: "echo", Payload: json.RawMessage(`{}`), MaxAttempts: 3, TimeoutSeconds: 30, RunAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	w1, _ := st.RegisterWorker(ctx, pid, "w1", "h", "v", []string{"default"}, nil, 1, json.RawMessage(`{}`), nil)
	w2, _ := st.RegisterWorker(ctx, pid, "w2", "h", "v", []string{"default"}, nil, 1, json.RawMessage(`{}`), nil)
	c1, err := st.ClaimJob(ctx, store.ClaimParams{ProjectID: pid, WorkerID: w1.ID, Queues: []string{"default"}, LeaseSeconds: 1})
	if err != nil || c1 == nil {
		t.Fatalf("claim1 err=%v nil=%v", err, c1 == nil)
	}
	// expire lease manually
	_, err = st.Pool.Exec(ctx, `UPDATE jobs SET lease_expires_at = now() - interval '10 seconds' WHERE id=$1`, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.Pool.Exec(ctx, `UPDATE job_leases SET expires_at = now() - interval '10 seconds' WHERE job_id=$1`, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	// recover expired leases so job becomes retryable
	_, _ = st.RecoverExpiredLeases(ctx, &pid)
	_, _ = st.Pool.Exec(ctx, `UPDATE jobs SET next_retry_at = now() - interval '1 second' WHERE id=$1`, j.ID)
	_, _ = st.PromoteDueJobs(ctx)
	// second worker claims
	c2, err := st.ClaimJob(ctx, store.ClaimParams{ProjectID: pid, WorkerID: w2.ID, Queues: []string{"default"}, LeaseSeconds: 30})
	if err != nil || c2 == nil {
		t.Fatalf("claim2 err=%v nil=%v", err, c2 == nil)
	}
	// stale worker tries to complete with old fencing token
	_, err = st.CompleteJob(ctx, store.CompleteJobParams{ProjectID: pid, JobID: j.ID, WorkerID: w1.ID, LeaseToken: c1.LeaseToken, FencingToken: c1.Job.FencingToken, Result: json.RawMessage(`{"stale":true}`)})
	if err == nil {
		t.Fatal("expected stale completion to fail")
	}
	// correct worker completes
	_, err = st.CompleteJob(ctx, store.CompleteJobParams{ProjectID: pid, JobID: j.ID, WorkerID: w2.ID, LeaseToken: c2.LeaseToken, FencingToken: c2.Job.FencingToken, Result: json.RawMessage(`{"ok":true}`)})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetJob(ctx, pid, j.ID)
	if got.Status != "succeeded" {
		t.Fatalf("status=%s", got.Status)
	}
}

func TestRetryThenDeadLetter(t *testing.T) {
	st, ctx, pid := testStore(t)
	j, err := st.CreateJob(ctx, store.CreateJobParams{ProjectID: pid, QueueName: "default", Type: "fail", Payload: json.RawMessage(`{}`), MaxAttempts: 2, TimeoutSeconds: 30, RunAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	w, _ := st.RegisterWorker(ctx, pid, "w", "h", "v", []string{"default"}, nil, 1, json.RawMessage(`{}`), nil)
	// attempt 1
	c1, err := st.ClaimJob(ctx, store.ClaimParams{ProjectID: pid, WorkerID: w.ID, Queues: []string{"default"}, LeaseSeconds: 30})
	if err != nil || c1 == nil {
		t.Fatal("claim1")
	}
	_, err = st.FailJob(ctx, store.FailJobParams{ProjectID: pid, JobID: j.ID, WorkerID: w.ID, LeaseToken: c1.LeaseToken, FencingToken: c1.Job.FencingToken, Error: "boom", Retryable: true, RetryDelay: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.Pool.Exec(ctx, `UPDATE jobs SET next_retry_at = now() - interval '1 second' WHERE id=$1`, j.ID)
	_, _ = st.PromoteDueJobs(ctx)
	// attempt 2
	c2, err := st.ClaimJob(ctx, store.ClaimParams{ProjectID: pid, WorkerID: w.ID, Queues: []string{"default"}, LeaseSeconds: 30})
	if err != nil || c2 == nil {
		t.Fatal("claim2")
	}
	_, err = st.FailJob(ctx, store.FailJobParams{ProjectID: pid, JobID: j.ID, WorkerID: w.ID, LeaseToken: c2.LeaseToken, FencingToken: c2.Job.FencingToken, Error: "boom2", Retryable: true, RetryDelay: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetJob(ctx, pid, j.ID)
	if got.Status != "dead_letter" {
		t.Fatalf("status=%s", got.Status)
	}
	dl, err := st.ListDeadLetters(ctx, pid, 10)
	if err != nil || len(dl) == 0 {
		t.Fatalf("dead letters=%v err=%v", dl, err)
	}
}

func TestIdempotencyAndProjectIsolation(t *testing.T) {
	st, ctx, pid := testStore(t)
	p2, err := st.CreateProject(ctx, "p2", "p2-"+uuid.New().String()[:8], "", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.EnsureDefaultQueue(ctx, p2.ID)
	key := "idem-1"
	j1, err := st.CreateJob(ctx, store.CreateJobParams{ProjectID: pid, QueueName: "default", Type: "echo", Payload: json.RawMessage(`{}`), MaxAttempts: 1, TimeoutSeconds: 30, RunAt: time.Now().UTC(), IdempotencyKey: &key})
	if err != nil {
		t.Fatal(err)
	}
	j2, err := st.CreateJob(ctx, store.CreateJobParams{ProjectID: pid, QueueName: "default", Type: "echo", Payload: json.RawMessage(`{}`), MaxAttempts: 1, TimeoutSeconds: 30, RunAt: time.Now().UTC(), IdempotencyKey: &key})
	if err != nil {
		t.Fatal(err)
	}
	if j1.ID != j2.ID {
		t.Fatalf("idempotency mismatch: %s %s", j1.ID, j2.ID)
	}
	// project isolation
	_, err = st.GetJob(ctx, p2.ID, j1.ID)
	if err == nil {
		t.Fatal("expected not found across projects")
	}
}

func TestQueuePauseResume(t *testing.T) {
	st, ctx, pid := testStore(t)
	q, err := st.GetQueueByName(ctx, pid, "default")
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateJob(ctx, store.CreateJobParams{ProjectID: pid, QueueName: "default", Type: "echo", Payload: json.RawMessage(`{}`), MaxAttempts: 1, TimeoutSeconds: 30, RunAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.SetQueuePaused(ctx, pid, q.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	w, _ := st.RegisterWorker(ctx, pid, "w", "h", "v", []string{"default"}, nil, 1, json.RawMessage(`{}`), nil)
	c, err := st.ClaimJob(ctx, store.ClaimParams{ProjectID: pid, WorkerID: w.ID, Queues: []string{"default"}, LeaseSeconds: 30})
	if err != nil {
		t.Fatal(err)
	}
	if c != nil {
		t.Fatal("expected no claim while paused")
	}
	_, err = st.SetQueuePaused(ctx, pid, q.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	c, err = st.ClaimJob(ctx, store.ClaimParams{ProjectID: pid, WorkerID: w.ID, Queues: []string{"default"}, LeaseSeconds: 30})
	if err != nil {
		t.Fatal(err)
	}
	if c == nil {
		t.Fatal("expected claim after resume")
	}
}

func TestWorkflowDependencyResolution(t *testing.T) {
	st, ctx, pid := testStore(t)
	def := workflows.Definition{Steps: []workflows.StepDef{
		{Key: "a", Name: "A", JobType: "echo"},
		{Key: "b", Name: "B", JobType: "echo", DependsOn: []string{"a"}},
		{Key: "c", Name: "C", JobType: "echo", DependsOn: []string{"a"}},
		{Key: "d", Name: "D", JobType: "echo", DependsOn: []string{"b", "c"}},
	}}
	wdef, _, err := st.CreateWorkflow(ctx, pid, "wf-"+uuid.New().String()[:8], "", def)
	if err != nil {
		t.Fatal(err)
	}
	run, err := st.CreateWorkflowRun(ctx, pid, wdef.ID, json.RawMessage(`{}`), "test")
	if err != nil {
		t.Fatal(err)
	}
	steps, err := st.ListWorkflowSteps(ctx, pid, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 4 {
		t.Fatalf("steps=%d", len(steps))
	}
	ready := 0
	for _, s := range steps {
		if s.Status == "ready" {
			ready++
		}
	}
	if ready != 1 {
		t.Fatalf("ready=%d want 1 (root)", ready)
	}
}
