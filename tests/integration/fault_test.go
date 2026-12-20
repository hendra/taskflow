package integration

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/hendra/taskflow/internal/store"
)

func TestWorkerCrashRecoveryAndIdempotentCompletion(t *testing.T) {
	st, ctx, pid := testStore(t)
	j, err := st.CreateJob(ctx, store.CreateJobParams{ProjectID: pid, QueueName: "default", Type: "echo", Payload: json.RawMessage(`{"x":1}`), MaxAttempts: 3, TimeoutSeconds: 30, RunAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	w1, _ := st.RegisterWorker(ctx, pid, "w1", "h", "v", []string{"default"}, nil, 1, json.RawMessage(`{}`), nil)
	w2, _ := st.RegisterWorker(ctx, pid, "w2", "h", "v", []string{"default"}, nil, 1, json.RawMessage(`{}`), nil)

	// worker 1 claims then "crashes" (no heartbeat/completion)
	c1, err := st.ClaimJob(ctx, store.ClaimParams{ProjectID: pid, WorkerID: w1.ID, Queues: []string{"default"}, LeaseSeconds: 1})
	if err != nil || c1 == nil {
		t.Fatalf("claim1 err=%v nil=%v", err, c1 == nil)
	}

	// expire lease
	_, err = st.Pool.Exec(ctx, `UPDATE jobs SET lease_expires_at = now() - interval '10 seconds' WHERE id=$1`, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.Pool.Exec(ctx, `UPDATE job_leases SET expires_at = now() - interval '10 seconds' WHERE job_id=$1`, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	n, err := st.RecoverExpiredLeases(ctx, &pid)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatalf("expected recovered>=1 got %d", n)
	}
	// Make retry due now for deterministic test.
	_, _ = st.Pool.Exec(ctx, `UPDATE jobs SET next_retry_at = now() - interval '1 second' WHERE id=$1 AND status IN ('retry_scheduled','available')`, j.ID)
	_, _ = st.PromoteDueJobs(ctx)

	// worker 2 claims and completes
	c2, err := st.ClaimJob(ctx, store.ClaimParams{ProjectID: pid, WorkerID: w2.ID, Queues: []string{"default"}, LeaseSeconds: 30})
	if err != nil || c2 == nil {
		t.Fatalf("claim2 err=%v nil=%v", err, c2 == nil)
	}
	if c2.Job.FencingToken <= c1.Job.FencingToken {
		t.Fatalf("expected fencing token increase: old=%d new=%d", c1.Job.FencingToken, c2.Job.FencingToken)
	}
	got, err := st.CompleteJob(ctx, store.CompleteJobParams{ProjectID: pid, JobID: j.ID, WorkerID: w2.ID, LeaseToken: c2.LeaseToken, FencingToken: c2.Job.FencingToken, Result: json.RawMessage(`{"ok":true}`)})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "succeeded" {
		t.Fatalf("status=%s", got.Status)
	}

	// stale worker completion after success must fail
	_, err = st.CompleteJob(ctx, store.CompleteJobParams{ProjectID: pid, JobID: j.ID, WorkerID: w1.ID, LeaseToken: c1.LeaseToken, FencingToken: c1.Job.FencingToken, Result: json.RawMessage(`{"stale":true}`)})
	if err == nil {
		t.Fatal("expected stale completion after recovery+success to fail")
	}
}
