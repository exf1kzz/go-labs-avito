//go:build integration

package outbox_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/exf1kzz/go-labs-avito/internal/infra/postgres/transaction"
	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
	"github.com/exf1kzz/go-labs-avito/internal/model"
	outboxrepo "github.com/exf1kzz/go-labs-avito/internal/repository/outbox"
	outboxworker "github.com/exf1kzz/go-labs-avito/internal/worker/outbox"
)

const integrationOutboxTable = "outbox_events"

type eventState struct {
	PublishedAt   *time.Time
	Attempts      int
	NextAttemptAt time.Time
	LastError     *string
}

func readEventState(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	id uuid.UUID,
) eventState {
	t.Helper()

	query, args, err := sq.Select(
		"published_at",
		"attempts",
		"next_attempt_at",
		"last_error",
	).
		From(integrationOutboxTable).
		Where(sq.Eq{"id": id}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	require.NoError(t, err)

	var state eventState
	err = pool.QueryRow(ctx, query, args...).Scan(
		&state.PublishedAt,
		&state.Attempts,
		&state.NextAttemptAt,
		&state.LastError,
	)
	require.NoError(t, err)

	return state
}

func setupWorkerDatabase(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()

	dsn := os.Getenv("DATABASE_URL")
	require.NotEmpty(t, dsn, "DATABASE_URL is required")

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, pool.Ping(ctx))

	return ctx, pool
}

func cleanupWorkerEvent(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
	t.Helper()

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cleanupCancel()

		query, args, err := sq.Delete(integrationOutboxTable).
			Where(sq.Eq{"id": id}).
			PlaceholderFormat(sq.Dollar).
			ToSql()
		if !assert.NoError(t, err) {
			return
		}

		_, err = pool.Exec(cleanupCtx, query, args...)
		assert.NoError(t, err)
	})
}

func TestWorkerRetryIntegration(t *testing.T) {
	ctx, pool := setupWorkerDatabase(t)

	manager := transaction.NewTransactionManager(pool)
	repository := outboxrepo.New(manager)

	now := time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)
	event := model.OutboxEvent{
		ID:            uuid.New(),
		AggregateType: "trip",
		AggregateID:   uuid.New(),
		EventType:     "trip.completed",
		Payload:       []byte(`{"event_type":"trip.completed"}`),
		CreatedAt:     now,
	}

	cleanupWorkerEvent(t, pool, event.ID)

	require.NoError(t, repository.Save(ctx, event))

	publisher := NewMockeventPublisher(gomock.NewController(t))
	sameEvent := gomock.Cond(func(saved model.OutboxEvent) bool {
		return saved.ID == event.ID
	})

	gomock.InOrder(
		publisher.EXPECT().Publish(gomock.Any(), sameEvent).Return(io.EOF),
		publisher.EXPECT().Publish(gomock.Any(), sameEvent).Return(nil),
	)

	backoff, err := retry.NewBackoff(retry.BackoffConfig{
		Initial:    100 * time.Millisecond,
		Max:        time.Second,
		Multiplier: 2,
		Jitter:     0,
	})
	require.NoError(t, err)

	worker, err := outboxworker.New(
		repository,
		publisher,
		manager,
		outboxworker.Config{
			BatchSize:      10,
			QueryTimeout:   time.Second,
			PublishTimeout: 2 * time.Second,
		},
		backoff,
		func() time.Time { return now },
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	require.NoError(t, err)

	require.NoError(t, worker.ProcessBatch(ctx))

	state := readEventState(t, ctx, pool, event.ID)
	assert.Nil(t, state.PublishedAt)
	assert.Equal(t, 1, state.Attempts)
	assert.WithinDuration(t, now.Add(100*time.Millisecond), state.NextAttemptAt, 0)
	require.NotNil(t, state.LastError)
	assert.Equal(t, io.EOF.Error(), *state.LastError)

	now = now.Add(50 * time.Millisecond)
	require.NoError(t, worker.ProcessBatch(ctx))

	state = readEventState(t, ctx, pool, event.ID)
	assert.Nil(t, state.PublishedAt)
	assert.Equal(t, 1, state.Attempts)

	now = now.Add(50 * time.Millisecond)
	require.NoError(t, worker.ProcessBatch(ctx))

	state = readEventState(t, ctx, pool, event.ID)
	require.NotNil(t, state.PublishedAt)
	assert.WithinDuration(t, now, *state.PublishedAt, 0)
	assert.Equal(t, 1, state.Attempts)
	assert.Nil(t, state.LastError)
}

func TestConcurrentWorkersIntegration(t *testing.T) {
	ctx, pool := setupWorkerDatabase(t)
	manager := transaction.NewTransactionManager(pool)
	repository := outboxrepo.New(manager)

	now := time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)
	event := model.OutboxEvent{
		ID:            uuid.New(),
		AggregateType: "trip",
		AggregateID:   uuid.New(),
		EventType:     "trip.completed",
		Payload:       []byte("{}"),
		CreatedAt:     now,
	}

	cleanupWorkerEvent(t, pool, event.ID)
	require.NoError(t, repository.Save(ctx, event))

	publishing := make(chan uuid.UUID, 2)
	release := make(chan struct{})

	publisher := NewMockeventPublisher(gomock.NewController(t))
	publisher.EXPECT().
		Publish(gomock.Any(), gomock.Any()).
		AnyTimes().
		DoAndReturn(func(ctx context.Context, saved model.OutboxEvent) error {
			select {
			case publishing <- saved.ID:
			case <-ctx.Done():
				return ctx.Err()
			}

			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})

	backoff, err := retry.NewBackoff(retry.BackoffConfig{
		Initial:    100 * time.Millisecond,
		Max:        time.Second,
		Multiplier: 2,
		Jitter:     0,
	})
	require.NoError(t, err)

	newWorker := func() *outboxworker.Worker {
		worker, err := outboxworker.New(
			repository,
			publisher,
			manager,
			outboxworker.Config{
				BatchSize:      1,
				QueryTimeout:   time.Second,
				PublishTimeout: 5 * time.Second,
			},
			backoff,
			func() time.Time { return now },
			slog.New(slog.NewTextHandler(io.Discard, nil)),
		)
		require.NoError(t, err)

		return worker
	}

	first := newWorker()
	second := newWorker()

	workerCtx, stopWorkers := context.WithCancel(ctx)
	done := make(chan struct{})
	var firstErr error

	t.Cleanup(func() {
		stopWorkers()
		<-done
	})

	go func() {
		defer close(done)
		firstErr = first.ProcessBatch(workerCtx)
	}()

	select {
	case id := <-publishing:
		assert.Equal(t, event.ID, id)
	case <-ctx.Done():
		t.Fatal("first worker did not start publishing")
	}

	require.NoError(t, second.ProcessBatch(workerCtx))
	assert.Empty(t, publishing)

	close(release)

	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("first worker did not finish")
	}

	require.NoError(t, firstErr)

	state := readEventState(t, ctx, pool, event.ID)
	require.NotNil(t, state.PublishedAt)

	require.NoError(t, second.ProcessBatch(workerCtx))
	assert.Empty(t, publishing)
}
