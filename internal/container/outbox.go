package container

import (
	"context"
	"fmt"
	"time"

	"github.com/exf1kzz/go-labs-avito/internal/config"
	"github.com/exf1kzz/go-labs-avito/internal/gateway/tripevents"
	kafkainfra "github.com/exf1kzz/go-labs-avito/internal/infra/kafka"
	"github.com/exf1kzz/go-labs-avito/internal/infra/postgres/transaction"
	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
	outboxrepo "github.com/exf1kzz/go-labs-avito/internal/repository/outbox"
	outboxworker "github.com/exf1kzz/go-labs-avito/internal/worker/outbox"
)

func (c *Container) startOutbox(
	ctx context.Context,
	cfg config.Config,
	producer *kafkainfra.RetryingProducer,
	manager *transaction.TransactionManager,
	backoff *retry.Backoff,
) error {
	published, err := c.meterProvider.Meter("trip-service/trip").Int64Counter("tripgo.events.published")
	if err != nil {
		return fmt.Errorf("create events published counter: %w", err)
	}

	publisher := tripevents.New(
		producer,
		cfg.Broker.EventsTopic,
		published,
	)

	worker, err := outboxworker.New(
		outboxrepo.New(manager),
		publisher,
		manager,
		outboxworker.Config{
			BatchSize:      cfg.Outbox.BatchSize,
			QueryTimeout:   cfg.Database.QueryTimeout,
			PublishTimeout: cfg.Broker.PublishTimeout,
		},
		backoff,
		time.Now,
		c.Logger,
	)
	if err != nil {
		return fmt.Errorf("create outbox worker: %w", err)
	}

	workerCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	ticker := outboxworker.NewSystemTicker(cfg.Outbox.PollInterval)
	done := make(chan struct{})

	c.outboxCancel = cancel
	c.outboxTicker = ticker
	c.outboxDone = done

	go func() {
		defer close(done)
		worker.Run(workerCtx, ticker)
	}()

	c.Logger.Info("outbox worker started",
		"interval", cfg.Outbox.PollInterval,
		"batch_size", cfg.Outbox.BatchSize,
	)

	return nil
}

func (c *Container) stopOutbox(ctx context.Context) error {
	if c.outboxCancel == nil {
		return nil
	}

	c.outboxCancel()
	c.outboxTicker.Stop()

	select {
	case <-c.outboxDone:
		c.Logger.Info("outbox worker stopped")
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop outbox worker: %w", ctx.Err())
	}
}
