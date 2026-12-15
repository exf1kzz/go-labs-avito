package retry_test

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
)

func TestBackoffDelay(t *testing.T) {
	backoff, err := retry.NewBackoff(retry.BackoffConfig{
		Initial:    100 * time.Millisecond,
		Max:        2 * time.Second,
		Multiplier: 2,
		Jitter:     0.2,
	})
	require.NoError(t, err)

	tests := []struct {
		name    string
		attempt int
		sample  float64
		want    time.Duration
	}{
		{
			name:   "first retry lower jitter bound",
			sample: 0,
			want:   80 * time.Millisecond,
		},
		{
			name:   "first retry without deviation",
			sample: 0.5,
			want:   100 * time.Millisecond,
		},
		{
			name:   "first retry upper jitter bound",
			sample: 1,
			want:   120 * time.Millisecond,
		},
		{
			name:    "second retry",
			attempt: 1,
			sample:  0.5,
			want:    200 * time.Millisecond,
		},
		{
			name:    "third retry",
			attempt: 2,
			sample:  0.5,
			want:    400 * time.Millisecond,
		},
		{
			name:    "exponential delay capped",
			attempt: 5,
			sample:  0.5,
			want:    2 * time.Second,
		},
		{
			name:    "jitter cannot exceed max",
			attempt: 5,
			sample:  1,
			want:    2 * time.Second,
		},
		{
			name:    "jitter remains active at cap",
			attempt: 5,
			sample:  0,
			want:    1600 * time.Millisecond,
		},
		{
			name:    "large attempt capped",
			attempt: 10000,
			sample:  0.5,
			want:    2 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, backoff.Delay(tt.attempt, tt.sample))
		})
	}
}

func TestNewBackoffInvalidConfig(t *testing.T) {
	tests := []struct {
		name   string
		change func(*retry.BackoffConfig)
	}{
		{
			name: "zero initial",
			change: func(cfg *retry.BackoffConfig) {
				cfg.Initial = 0
			},
		},
		{
			name: "negative initial",
			change: func(cfg *retry.BackoffConfig) {
				cfg.Initial = -time.Second
			},
		},
		{
			name: "max below initial",
			change: func(cfg *retry.BackoffConfig) {
				cfg.Max = 50 * time.Millisecond
			},
		},
		{
			name: "multiplier below one",
			change: func(cfg *retry.BackoffConfig) {
				cfg.Multiplier = 0.5
			},
		},
		{
			name: "multiplier equals one",
			change: func(cfg *retry.BackoffConfig) {
				cfg.Multiplier = 1
			},
		},
		{
			name: "nan multiplier",
			change: func(cfg *retry.BackoffConfig) {
				cfg.Multiplier = math.NaN()
			},
		},
		{
			name: "infinite multiplier",
			change: func(cfg *retry.BackoffConfig) {
				cfg.Multiplier = math.Inf(1)
			},
		},
		{
			name: "negative jitter",
			change: func(cfg *retry.BackoffConfig) {
				cfg.Jitter = -0.1
			},
		},
		{
			name: "jitter above one",
			change: func(cfg *retry.BackoffConfig) {
				cfg.Jitter = 1.1
			},
		},
		{
			name: "nan jitter",
			change: func(cfg *retry.BackoffConfig) {
				cfg.Jitter = math.NaN()
			},
		},
		{
			name: "infinite jitter",
			change: func(cfg *retry.BackoffConfig) {
				cfg.Jitter = math.Inf(1)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := retry.BackoffConfig{
				Initial:    100 * time.Millisecond,
				Max:        2 * time.Second,
				Multiplier: 2,
				Jitter:     0.2,
			}
			tt.change(&cfg)

			backoff, err := retry.NewBackoff(cfg)

			require.Error(t, err)
			assert.Nil(t, backoff)
		})
	}
}

func TestBackoffWithoutJitter(t *testing.T) {
	backoff, err := retry.NewBackoff(retry.BackoffConfig{
		Initial:    100 * time.Millisecond,
		Max:        2 * time.Second,
		Multiplier: 2,
		Jitter:     0,
	})
	require.NoError(t, err)

	for _, sample := range []float64{0, 0.5, 1} {
		assert.Equal(t, 400*time.Millisecond, backoff.Delay(2, sample))
	}
}
