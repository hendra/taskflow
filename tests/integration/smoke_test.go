package integration

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hendra/taskflow/internal/database"
	"github.com/hendra/taskflow/internal/observability"
	"github.com/hendra/taskflow/internal/store"
)

func TestSmokeJobLifecycle(t *testing.T) {
	if os.Getenv("TASKFLOW_INTEGRATION_TESTS") != "1" {
		t.Skip("set TASKFLOW_INTEGRATION_TESTS=1 to run")
	}
	dbURL := os.Getenv("TASKFLOW_DATABASE_URL")
	if dbURL == "" {
		t.Fatal("TASKFLOW_DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Connect(ctx, dbURL, 5, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	logger := observability.NewLogger("error", "text")
	if err := db.Migrate(ctx, logger); err != nil {
		t.Fatal(err)
	}
	st := store.New(db.Pool)
	// create project directly
	p, err := st.CreateProject(ctx, "itest", "itest-"+uuid.New().String()[:8], "", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.EnsureDefaultQueue(ctx, p.ID)
	j, err := st.CreateJob(ctx, store.CreateJobParams{ProjectID: p.ID, QueueName: "default", Type: "echo", Payload: []byte(`{"x":1}`), MaxAttempts: 3, TimeoutSeconds: 30, RunAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	w, err := st.RegisterWorker(ctx, p.ID, "w1", "host", "dev", []string{"default"}, []string{}, 1, []byte(`{}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := st.ClaimJob(ctx, store.ClaimParams{ProjectID: p.ID, WorkerID: w.ID, Queues: []string{"default"}, LeaseSeconds: 30})
	if err != nil {
		t.Fatal(err)
	}
	if claimed == nil {
		t.Fatal("expected claim")
	}
	_, err = st.CompleteJob(ctx, store.CompleteJobParams{ProjectID: p.ID, JobID: j.ID, WorkerID: w.ID, LeaseToken: claimed.LeaseToken, FencingToken: claimed.Job.FencingToken, Result: []byte(`{"ok":true}`)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.GetJob(ctx, p.ID, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "succeeded" {
		t.Fatalf("status=%s", got.Status)
	}
}
