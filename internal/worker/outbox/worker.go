package outbox

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

const batchOverheadOperations = 3

type Config struct {
	BatchSize      int
	QueryTimeout   time.Duration
	PublishTimeout time.Duration
}

type Worker struct {
	repository eventRepository
	publisher  eventPublisher
	txManager  transactionManager
	cfg        Config
	backoff    *retry.Backoff
	now        func() time.Time
	logger     *slog.Logger
}

func New(
	repository eventRepository,
	publisher eventPublisher,
	txManager transactionManager,
	cfg Config,
	backoff *retry.Backoff,
	now func() time.Time,
	logger *slog.Logger,
) (*Worker, error) {
	if cfg.BatchSize <= 0 {
		return nil, fmt.Errorf("outbox batch size must be positive")
	}
	if cfg.QueryTimeout <= 0 {
		return nil, fmt.Errorf("outbox query timeout must be positive")
	}
	if cfg.PublishTimeout <= 0 {
		return nil, fmt.Errorf("outbox publish timeout must be positive")
	}
	if backoff == nil {
		return nil, fmt.Errorf("outbox backoff must not be nil")
	}
	if now == nil {
		return nil, fmt.Errorf("outbox clock must not be nil")
	}
	if logger == nil {
		return nil, fmt.Errorf("outbox logger must not be nil")
	}

	return &Worker{
		repository: repository,
		publisher:  publisher,
		txManager:  txManager,
		cfg:        cfg,
		backoff:    backoff,
		now:        now,
		logger:     logger,
	}, nil
}

func (w *Worker) ProcessBatch(ctx context.Context) error {
	budget := time.Duration(w.cfg.BatchSize)*(w.cfg.PublishTimeout+w.cfg.QueryTimeout) + batchOverheadOperations*w.cfg.QueryTimeout

	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	err := w.txManager.Do(ctx, func(txCtx context.Context) error {
		queryCtx, cancel := context.WithTimeout(txCtx, w.cfg.QueryTimeout)
		events, err := w.repository.FetchPending(queryCtx, w.now().UTC(), w.cfg.BatchSize)
		cancel()
		if err != nil {
			return err
		}

		for _, event := range events {
			if err := txCtx.Err(); err != nil {
				return err
			}

			if err := w.publishOne(txCtx, event); err != nil {
				return fmt.Errorf("process outbox event %s: %w", event.ID, err)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("process outbox batch: %w", err)
	}

	return nil
}

func (w *Worker) publishOne(ctx context.Context, event model.OutboxEvent) error {
	publishCtx, cancel := context.WithTimeout(ctx, w.cfg.PublishTimeout)
	publishErr := w.publisher.Publish(publishCtx, event)
	cancel()

	if err := ctx.Err(); err != nil {
		return err
	}

	queryCtx, cancel := context.WithTimeout(ctx, w.cfg.QueryTimeout)
	defer cancel()

	if publishErr == nil {
		return w.repository.MarkPublished(queryCtx, event.ID, w.now().UTC())
	}

	delay := w.backoff.Delay(event.Attempts, rand.Float64())
	nextAttemptAt := w.now().UTC().Add(delay)

	if err := w.repository.MarkFailed(
		queryCtx,
		event.ID,
		nextAttemptAt,
		publishErr.Error(),
	); err != nil {
		return err
	}

	w.logger.WarnContext(ctx, "outbox event publication postponed",
		"event_id", event.ID.String(),
		"trip_id", event.AggregateID.String(),
		"next_attempt_at", nextAttemptAt,
		"error", publishErr,
	)

	return nil
}
