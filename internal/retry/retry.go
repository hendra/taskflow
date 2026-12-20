package retry

import (
	"math"
	"math/rand/v2"
	"time"
)

type Policy struct {
	MaxAttempts int           `json:"max_attempts"`
	BaseDelay   time.Duration `json:"base_delay"`
	MaxDelay    time.Duration `json:"max_delay"`
	Jitter      bool          `json:"jitter"`
}

func Default() Policy {
	return Policy{MaxAttempts: 5, BaseDelay: 1 * time.Second, MaxDelay: 5 * time.Minute, Jitter: true}
}

func (p Policy) NextDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := float64(p.BaseDelay) * math.Pow(2, float64(attempt-1))
	if p.MaxDelay > 0 && d > float64(p.MaxDelay) {
		d = float64(p.MaxDelay)
	}
	delay := time.Duration(d)
	if p.Jitter && delay > 0 {
		// Full jitter in [delay/2, delay]
		half := int64(delay / 2)
		if half > 0 {
			delay = time.Duration(half) + time.Duration(rand.Int64N(half+1))
		}
	}
	if delay < 0 {
		delay = p.BaseDelay
	}
	return delay
}

func (p Policy) ShouldRetry(attemptCount, maxAttempts int, retryable bool) bool {
	if !retryable {
		return false
	}
	limit := p.MaxAttempts
	if maxAttempts > 0 {
		limit = maxAttempts
	}
	return attemptCount < limit
}
