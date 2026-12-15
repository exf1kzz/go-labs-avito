package ratelimit

import (
	"fmt"
	"math"
	"sync"
	"time"
)

type Limiter struct {
	mu      sync.Mutex
	rps     float64
	burst   float64
	tokens  float64
	updated time.Time
	now     func() time.Time
}

func New(rps float64, burst int, now func() time.Time) (*Limiter, error) {
	if math.IsNaN(rps) || math.IsInf(rps, 0) || rps <= 0 {
		return nil, fmt.Errorf("rate limit rps must be finite and positive")
	}

	if burst <= 0 {
		return nil, fmt.Errorf("rate limit burst must be positive")
	}

	if now == nil {
		return nil, fmt.Errorf("rate limit clock must not be nil")
	}

	return &Limiter{
		rps:     rps,
		burst:   float64(burst),
		tokens:  float64(burst),
		updated: now(),
		now:     now,
	}, nil
}

func (l *Limiter) Allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if now.After(l.updated) {
		elapsed := now.Sub(l.updated).Seconds()
		l.tokens = math.Min(l.burst, l.tokens+elapsed*l.rps)
		l.updated = now
	}

	if l.tokens < 1 {
		return false
	}

	l.tokens--
	return true
}
