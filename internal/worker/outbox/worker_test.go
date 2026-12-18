package outbox_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
	"go.uber.org/mock/gomock"

	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
	"github.com/exf1kzz/go-labs-avito/internal/model"
	"github.com/exf1kzz/go-labs-avito/internal/worker/outbox"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestProcessBatch(t *testing.T) {
	tests := []struct {
		name       string
		publishErr error
	}{
		{name: "published"},
		{name: "publication postponed", publishErr: io.EOF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repository := NewMockeventRepository(ctrl)
			publisher := NewMockeventPublisher(ctrl)
			manager := NewMocktransactionManager(ctrl)

			now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
			event := model.OutboxEvent{
				ID:          uuid.New(),
				AggregateID: uuid.New(),
				Attempts:    2,
			}

			manager.EXPECT().
				Do(gomock.Any(), gomock.Any()).
				DoAndReturn(func(
					ctx context.Context,
					fn func(context.Context) error,
				) error {
					return fn(ctx)
				})

			fetch := repository.EXPECT().FetchPending(gomock.Any(), now, 10).Return([]model.OutboxEvent{event}, nil)

			publish := publisher.EXPECT().Publish(gomock.Any(), event).Return(tt.publishErr)

			var save *gomock.Call
			if tt.publishErr == nil {
				save = repository.EXPECT().MarkPublished(gomock.Any(), event.ID, now).Return(nil)
			} else {
				save = repository.EXPECT().
					MarkFailed(
						gomock.Any(),
						event.ID,
						now.Add(400*time.Millisecond),
						tt.publishErr.Error(),
					).
					Return(nil)
			}

			gomock.InOrder(fetch, publish, save)

			backoff, err := retry.NewBackoff(retry.BackoffConfig{
				Initial:    100 * time.Millisecond,
				Max:        time.Second,
				Multiplier: 2,
				Jitter:     0,
			})
			require.NoError(t, err)

			logger := slog.New(slog.NewTextHandler(io.Discard, nil))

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
				func() time.Time { return now },
				logger,
			)
			require.NoError(t, err)

			require.NoError(t, worker.ProcessBatch(t.Context()))
		})
	}
}
