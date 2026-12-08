package broker_test

import (
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

func TestRetryPolicyDelay(t *testing.T) {
	policy := broker.RetryPolicy{MaxAttempts: 6, BaseDelay: time.Second, MaxDelay: 5 * time.Second}

	tests := []struct {
		name    string
		attempt int
		ceiling time.Duration
	}{
		{name: "first", attempt: 1, ceiling: time.Second},
		{name: "second", attempt: 2, ceiling: 2 * time.Second},
		{name: "third", attempt: 3, ceiling: 4 * time.Second},
		{name: "capped", attempt: 4, ceiling: 5 * time.Second},
		{name: "far_beyond_cap", attempt: 500, ceiling: 5 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for range 200 {
				got := policy.Delay(tt.attempt)

				if got < tt.ceiling/2 || got > tt.ceiling {
					t.Fatalf("Delay(%d) = %v, want within [%v, %v]", tt.attempt, got, tt.ceiling/2, tt.ceiling)
				}
			}
		})
	}
}

func TestRetryPolicyExhausted(t *testing.T) {
	policy := broker.RetryPolicy{MaxAttempts: 4, BaseDelay: time.Second, MaxDelay: time.Second}

	tests := []struct {
		name    string
		attempt int
		want    bool
	}{
		{name: "first", attempt: 1, want: false},
		{name: "before_limit", attempt: 3, want: false},
		{name: "at_limit", attempt: 4, want: true},
		{name: "past_limit", attempt: 5, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := policy.Exhausted(tt.attempt); got != tt.want {
				t.Errorf("Exhausted(%d) = %t, want %t", tt.attempt, got, tt.want)
			}
		})
	}
}
