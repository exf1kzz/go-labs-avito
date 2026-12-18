package ratelimit_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/exf1kzz/go-labs-avito/internal/infra/ratelimit"
)

func TestLimiterBurstAndRefill(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	limiter, err := ratelimit.New(10, 2, func() time.Time {
		return now
	})
	require.NoError(t, err)

	require.True(t, limiter.Allow())
	require.True(t, limiter.Allow())
	require.False(t, limiter.Allow())

	for range 10 {
		now = now.Add(100 * time.Millisecond)

		require.True(t, limiter.Allow())
		require.False(t, limiter.Allow())
	}

	now = now.Add(time.Hour)

	assert.True(t, limiter.Allow())
	assert.True(t, limiter.Allow())
	assert.False(t, limiter.Allow())
}

func TestLimiterConcurrent(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	limiter, err := ratelimit.New(10, 20, func() time.Time {
		return now
	})
	require.NoError(t, err)

	var allowed atomic.Int64
	var wg sync.WaitGroup

	for range 100 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if limiter.Allow() {
				allowed.Add(1)
			}
		}()
	}

	wg.Wait()

	assert.Equal(t, int64(20), allowed.Load())
}

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
