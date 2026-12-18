//go:build integration

package outbox_test

import (
	"context"
	"os"
	"testing"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/exf1kzz/go-labs-avito/internal/infra/postgres/transaction"
	"github.com/exf1kzz/go-labs-avito/internal/model"
	"github.com/exf1kzz/go-labs-avito/internal/repository/outbox"
)

func setupOutbox(t *testing.T) (
	context.Context,
	*pgxpool.Pool,
	*transaction.TransactionManager,
	*outbox.Repository,
) {
	t.Helper()

	dsn := os.Getenv("DATABASE_URL")
	require.NotEmpty(t, dsn, "DATABASE_URL is required")

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	require.NoError(t, pool.Ping(ctx))

	manager := transaction.NewTransactionManager(pool)

	return ctx, pool, manager, outbox.New(manager)
}

func TestPendingOrderAndSkipLocked(t *testing.T) {
	ctx, pool, manager, repository := setupOutbox(t)
	aggregateID := uuid.New()
	now := time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		query, args, err := sq.Delete("outbox_events").
			Where(sq.Eq{"aggregate_id": aggregateID}).
			PlaceholderFormat(sq.Dollar).
			ToSql()
		if !assert.NoError(t, err) {
			return
		}

		_, err = pool.Exec(cleanupCtx, query, args...)
		assert.NoError(t, err)
	})

	baseline, err := repository.CountPending(ctx)
	require.NoError(t, err)

	first := model.OutboxEvent{
		ID:            uuid.New(),
		AggregateType: "trip",
		AggregateID:   aggregateID,
		EventType:     "trip.completed",
		Payload:       []byte(`{"event_type":"trip.completed"}`),
		CreatedAt:     now.Add(-2 * time.Second),
	}
	second := first
	second.ID = uuid.New()
	second.CreatedAt = now.Add(-time.Second)

	require.NoError(t, repository.Save(ctx, first))
	require.NoError(t, repository.Save(ctx, second))

	count, err := repository.CountPending(ctx)
	require.NoError(t, err)
	assert.Equal(t, baseline+2, count)

	var selected, skipped []model.OutboxEvent

	err = manager.Do(ctx, func(firstCtx context.Context) error {
		var err error
		selected, err = repository.FetchPending(firstCtx, now, 10)
		if err != nil {
			return err
		}

		err = manager.Do(ctx, func(secondCtx context.Context) error {
			skipped, err = repository.FetchPending(secondCtx, now, 10)
			return err
		})
		if err != nil {
			return err
		}

		for _, event := range selected {
			if err := repository.MarkPublished(firstCtx, event.ID, now); err != nil {
				return err
			}
		}

		return nil
	})
	require.NoError(t, err)
	require.Len(t, selected, 1)
	assert.Equal(t, first.ID, selected[0].ID)
	assert.Empty(t, skipped)

	var remaining []model.OutboxEvent

	err = manager.Do(ctx, func(txCtx context.Context) error {
		var err error
		remaining, err = repository.FetchPending(txCtx, now, 10)
		if err != nil {
			return err
		}

		for _, event := range remaining {
			if err := repository.MarkPublished(txCtx, event.ID, now); err != nil {
				return err
			}
		}

		return nil
	})
	require.NoError(t, err)
	require.Len(t, remaining, 1)
	assert.Equal(t, second.ID, remaining[0].ID)

	count, err = repository.CountPending(ctx)
	require.NoError(t, err)
	assert.Equal(t, baseline, count)
}
