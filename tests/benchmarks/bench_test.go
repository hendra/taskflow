package benchmarks

import (
	"testing"
	"time"

	"github.com/hendra/taskflow/internal/jobs"
	"github.com/hendra/taskflow/internal/retry"
)

func BenchmarkRetryDelay(b *testing.B) {
	p := retry.Policy{MaxAttempts: 10, BaseDelay: time.Second, MaxDelay: 5 * time.Minute, Jitter: true}
	for i := 0; i < b.N; i++ {
		_ = p.NextDelay(i%10 + 1)
	}
}

func BenchmarkJobStateTransition(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = jobs.CanTransition(jobs.StatusPending, jobs.StatusAvailable)
		_ = jobs.CanTransition(jobs.StatusRunning, jobs.StatusSucceeded)
		_ = jobs.CanTransition(jobs.StatusRunning, jobs.StatusRetryScheduled)
	}
}
