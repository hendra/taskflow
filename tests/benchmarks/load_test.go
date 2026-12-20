package benchmarks

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/database"
	"github.com/hendra/taskflow/internal/observability"
	"github.com/hendra/taskflow/internal/store"
)

// BenchmarkSubmitClaimComplete measures job throughput against a real Postgres.
// Reproducible: set TASKFLOW_BENCH_DATABASE_URL (or TASKFLOW_DATABASE_URL) and run:
//
//	go test ./tests/benchmarks/... -run TestLoadHarness -count=1 -v
//
// This is a harness-style test (reports ops/sec) rather than a microbenchmark.
func TestLoadHarness(t *testing.T) {
	dbURL := os.Getenv("TASKFLOW_BENCH_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("TASKFLOW_DATABASE_URL")
	}
	if dbURL == "" {
		t.Skip("set TASKFLOW_BENCH_DATABASE_URL or TASKFLOW_DATABASE_URL to run load harness")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	db, err := database.Connect(ctx, dbURL, 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	logger := observability.NewLogger("error", "text")
	if err := db.Migrate(ctx, logger); err != nil {
		t.Fatal(err)
	}
	st := store.New(db.Pool)
	p, err := st.CreateProject(ctx, "bench", "bench-"+uuid.New().String()[:8], "", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.EnsureDefaultQueue(ctx, p.ID)
	w, err := st.RegisterWorker(ctx, p.ID, "bench-worker", "host", "dev", []string{"default"}, []string{"echo"}, 10, json.RawMessage(`{}`), nil)
	if err != nil {
		t.Fatal(err)
	}

	const n = 200
	payload := json.RawMessage(`{"bench":true}`)
	start := time.Now()
	for i := 0; i < n; i++ {
		_, err := st.CreateJob(ctx, store.CreateJobParams{ProjectID: p.ID, QueueName: "default", Type: "echo", Payload: payload, MaxAttempts: 1, TimeoutSeconds: 30, RunAt: time.Now().UTC()})
		if err != nil {
			t.Fatalf("submit %d: %v", i, err)
		}
	}
	submitDur := time.Since(start)

	claimed := 0
	startClaim := time.Now()
	for claimed < n {
		j, err := st.ClaimJob(ctx, store.ClaimParams{ProjectID: p.ID, WorkerID: w.ID, Queues: []string{"default"}, LeaseSeconds: 30})
		if err != nil {
			t.Fatalf("claim: %v", err)
		}
		if j == nil {
			t.Fatalf("claimed only %d/%d", claimed, n)
		}
		_, err = st.CompleteJob(ctx, store.CompleteJobParams{ProjectID: p.ID, JobID: j.Job.ID, WorkerID: w.ID, LeaseToken: j.LeaseToken, FencingToken: j.Job.FencingToken, Result: json.RawMessage(`{"ok":true}`)})
		if err != nil {
			t.Fatalf("complete: %v", err)
		}
		claimed++
	}
	claimCompleteDur := time.Since(startClaim)
	total := submitDur + claimCompleteDur
	fmt.Printf("LOAD_HARNESS jobs=%d submit=%s submit_ops_sec=%.2f claim_complete=%s claim_complete_ops_sec=%.2f total=%s total_ops_sec=%.2f\n",
		n, submitDur, float64(n)/submitDur.Seconds(), claimCompleteDur, float64(n)/claimCompleteDur.Seconds(), total, float64(n)/total.Seconds())
	if submitDur <= 0 || claimCompleteDur <= 0 {
		t.Fatal("invalid durations")
	}
}
