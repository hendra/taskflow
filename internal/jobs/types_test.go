package jobs

import "testing"

func TestCanTransition(t *testing.T) {
	cases := []struct {
		from, to Status
		ok       bool
	}{
		{StatusPending, StatusAvailable, true},
		{StatusAvailable, StatusRunning, true},
		{StatusRunning, StatusSucceeded, true},
		{StatusRunning, StatusRetryScheduled, true},
		{StatusRunning, StatusDeadLetter, true},
		{StatusRetryScheduled, StatusAvailable, true},
		{StatusSucceeded, StatusRunning, false},
		{StatusDeadLetter, StatusAvailable, false}, // manual replay handled via explicit update
		{StatusCancelled, StatusRunning, false},
	}
	for _, c := range cases {
		if got := CanTransition(c.from, c.to); got != c.ok {
			t.Fatalf("CanTransition(%s,%s)=%v want %v", c.from, c.to, got, c.ok)
		}
	}
}
