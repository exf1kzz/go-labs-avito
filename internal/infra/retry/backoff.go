package retry

import (
	"fmt"
	"math"
	"time"
)

type BackoffConfig struct {
	Initial    time.Duration
	Max        time.Duration
	Multiplier float64
	Jitter     float64
}

type Backoff struct {
	cfg BackoffConfig
}

func NewBackoff(cfg BackoffConfig) (*Backoff, error) {
	if cfg.Initial <= 0 {
		return nil, fmt.Errorf("backoff initial must be positive")
	}

	if cfg.Max < cfg.Initial {
		return nil, fmt.Errorf("backoff max must be at least initial")
	}

	if math.IsNaN(cfg.Multiplier) || math.IsInf(cfg.Multiplier, 0) || cfg.Multiplier <= 1 {
		return nil, fmt.Errorf("backoff multiplier must be finite and greater than 1")
	}

	if math.IsNaN(cfg.Jitter) || math.IsInf(cfg.Jitter, 0) || cfg.Jitter < 0 || cfg.Jitter > 1 {
		return nil, fmt.Errorf("backoff jitter must be between 0 and 1")
	}

	return &Backoff{cfg: cfg}, nil
}

func (b *Backoff) Delay(attempt int, sample float64) time.Duration {
	base := float64(b.cfg.Initial) * math.Pow(b.cfg.Multiplier, float64(attempt))
	base = math.Min(base, float64(b.cfg.Max))

	factor := 1 + b.cfg.Jitter * (2 * sample - 1)
	delay := base * factor

	if delay >= float64(b.cfg.Max) {
		return b.cfg.Max
	}

	return time.Duration(delay)
}
