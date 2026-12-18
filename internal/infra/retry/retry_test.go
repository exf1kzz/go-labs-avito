package retry_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
)

func newTestBackoff(t *testing.T) *retry.Backoff {
	t.Helper()

	backoff, err := retry.NewBackoff(retry.BackoffConfig{
		Initial:    100 * time.Millisecond,
		Max:        2 * time.Second,
		Multiplier: 2,
		Jitter:     0,
	})
	require.NoError(t, err)

	return backoff
}

func TestRetrierDo(t *testing.T) {
	temporaryErr := errors.New("temporary failure")
	serverDelay := 3 * time.Second
	zeroDelay := time.Duration(0)

	tests := []struct {
		name        string
		maxAttempts int
		failures    int
		decision    retry.Decision
		timeout     time.Duration
		wantCalls   int
		wantElapsed time.Duration
		wantErr     error
	}{
		{
			name:        "success immediately",
			maxAttempts: 3,
			wantCalls:   1,
		},
		{
			name:        "success after retries",
			maxAttempts: 3,
			failures:    2,
			decision:    retry.Decision{Retry: true},
			wantCalls:   3,
			wantElapsed: 300 * time.Millisecond,
		},
		{
			name:        "attempts exhausted",
			maxAttempts: 3,
			failures:    100,
			decision:    retry.Decision{Retry: true},
			wantCalls:   3,
			wantElapsed: 300 * time.Millisecond,
			wantErr:     temporaryErr,
		},
		{
			name:        "non retryable error",
			maxAttempts: 3,
			failures:    100,
			wantCalls:   1,
			wantErr:     temporaryErr,
		},
		{
			name:        "single attempt",
			maxAttempts: 1,
			failures:    100,
			decision:    retry.Decision{Retry: true},
			wantCalls:   1,
			wantErr:     temporaryErr,
		},
		{
			name:        "server delay overrides backoff and cap",
			maxAttempts: 3,
			failures:    1,
			decision: retry.Decision{
				Retry:      true,
				RetryAfter: &serverDelay,
			},
			wantCalls:   2,
			wantElapsed: 3 * time.Second,
		},
		{
			name:        "zero server delay",
			maxAttempts: 3,
			failures:    1,
			decision: retry.Decision{
				Retry:      true,
				RetryAfter: &zeroDelay,
			},
			wantCalls: 2,
		},
		{
			name:        "task deadline interrupts backoff",
			maxAttempts: 3,
			failures:    100,
			decision:    retry.Decision{Retry: true},
			timeout:     150 * time.Millisecond,
			wantCalls:   2,
			wantElapsed: 150 * time.Millisecond,
			wantErr:     context.DeadlineExceeded,
		},
		{
			name:        "task deadline interrupts server delay",
			maxAttempts: 3,
			failures:    100,
			decision: retry.Decision{
				Retry:      true,
				RetryAfter: &serverDelay,
			},
			timeout:     150 * time.Millisecond,
			wantCalls:   1,
			wantElapsed: 150 * time.Millisecond,
			wantErr:     context.DeadlineExceeded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				retrier, err := retry.New(
					tt.maxAttempts,
					newTestBackoff(t),
					func(error) retry.Decision {
						return tt.decision
					},
				)
				require.NoError(t, err)

				ctx := t.Context()
				if tt.timeout > 0 {
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, tt.timeout)
					defer cancel()
				}

				calls := 0
				started := time.Now()

				err = retrier.Do(ctx, func(context.Context) error {
					calls++
					if calls <= tt.failures {
						return temporaryErr
					}

					return nil
				})

				if tt.wantErr == nil {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, tt.wantErr)
				}

				assert.Equal(t, tt.wantCalls, calls)
				assert.Equal(t, tt.wantElapsed, time.Since(started))
			})
		})
	}
}

func TestRetrierCancelDuringWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		retrier, err := retry.New(
			3,
			newTestBackoff(t),
			func(error) retry.Decision {
				return retry.Decision{Retry: true}
			},
		)
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		calls := 0
		result := make(chan error, 1)
		started := time.Now()

		go func() {
			result <- retrier.Do(ctx, func(context.Context) error {
				calls++
				return errors.New("temporary failure")
			})
		}()

		synctest.Wait()
		require.Equal(t, 1, calls)

		cancel()

		require.ErrorIs(t, <-result, context.Canceled)
		assert.Equal(t, 1, calls)
		assert.Equal(t, time.Duration(0), time.Since(started))
	})
}

func TestRetrierAlreadyCanceled(t *testing.T) {
	retrier, err := retry.New(
		3,
		newTestBackoff(t),
		func(error) retry.Decision {
			return retry.Decision{Retry: true}
		},
	)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	calls := 0
	err = retrier.Do(ctx, func(context.Context) error {
		calls++
		return nil
	})

	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, calls)
}

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
