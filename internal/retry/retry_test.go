package retry

import (
	"testing"
	"time"
)

func TestNextDelayBounds(t *testing.T) {
	p := Policy{MaxAttempts: 5, BaseDelay: time.Second, MaxDelay: 10 * time.Second, Jitter: false}
	if d := p.NextDelay(1); d != time.Second {
		t.Fatalf("attempt1=%v", d)
	}
	if d := p.NextDelay(2); d != 2*time.Second {
		t.Fatalf("attempt2=%v", d)
	}
	if d := p.NextDelay(10); d != 10*time.Second {
		t.Fatalf("capped=%v", d)
	}
}

func TestShouldRetry(t *testing.T) {
	p := Default()
	if !p.ShouldRetry(1, 3, true) {
		t.Fatal("expected retry")
	}
	if p.ShouldRetry(3, 3, true) {
		t.Fatal("should not retry at max")
	}
	if p.ShouldRetry(1, 3, false) {
		t.Fatal("non-retryable")
	}
}
