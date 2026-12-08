package broker

import (
	"math/rand/v2"
	"time"
)

type RetryPolicy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{
		MaxAttempts: 4,
		BaseDelay:   time.Second,
		MaxDelay:    30 * time.Second,
	}
}

func (p RetryPolicy) Exhausted(attempt int) bool {
	return attempt >= p.MaxAttempts
}

func (p RetryPolicy) Delay(attempt int) time.Duration {
	delay := p.BaseDelay

	for step := 1; step < attempt && delay < p.MaxDelay; step++ {
		delay *= 2
	}

	delay = min(delay, p.MaxDelay)
	half := delay / 2

	if half <= 0 {
		return delay
	}

	return half + rand.N(half+1)
}
