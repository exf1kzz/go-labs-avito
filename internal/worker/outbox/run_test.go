package outbox_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
	"github.com/exf1kzz/go-labs-avito/internal/worker/outbox"
)

type fakeTicker struct {
	ch chan time.Time
}

func (t *fakeTicker) C() <-chan time.Time {
	return t.ch
}

func (t *fakeTicker) Stop() {}

func TestRunContinuesAfterFailure(t *testing.T) {
	tests := []struct {
		name  string
		panic bool
	}{
		{name: "error"},
		{name: "panic", panic: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctrl := gomock.NewController(t)
				repository := NewMockeventRepository(ctrl)
				publisher := NewMockeventPublisher(ctrl)
				manager := NewMocktransactionManager(ctrl)

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				first := manager.EXPECT().
					Do(gomock.Any(), gomock.Any()).
					DoAndReturn(func(
						context.Context,
						func(context.Context) error,
					) error {
						if tt.panic {
							panic("batch panic")
						}
						return io.EOF
					})

				second := manager.EXPECT().
					Do(gomock.Any(), gomock.Any()).
					DoAndReturn(func(
						context.Context,
						func(context.Context) error,
					) error {
						cancel()
						return nil
					})

				gomock.InOrder(first, second)

				backoff, err := retry.NewBackoff(retry.BackoffConfig{
					Initial:    100 * time.Millisecond,
					Max:        time.Second,
					Multiplier: 2,
					Jitter:     0,
				})
				require.NoError(t, err)

				worker, err := outbox.New(
					repository,
					publisher,
					manager,
					outbox.Config{
						BatchSize:      10,
						QueryTimeout:   time.Second,
						PublishTimeout: 2 * time.Second,
					},
					backoff,
					time.Now,
					slog.New(slog.NewTextHandler(io.Discard, nil)),
				)
				require.NoError(t, err)

				ticker := &fakeTicker{
					ch: make(chan time.Time, 2),
				}
				ticker.ch <- time.Now()
				ticker.ch <- time.Now()

				worker.Run(ctx, ticker)
			})
		})
	}
}
