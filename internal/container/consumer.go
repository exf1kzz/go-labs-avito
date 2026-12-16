package container

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"go.opentelemetry.io/otel/metric"

	"github.com/exf1kzz/go-labs-avito/internal/config"
	"github.com/exf1kzz/go-labs-avito/internal/consumer/tripcommands"
	kafkainfra "github.com/exf1kzz/go-labs-avito/internal/infra/kafka"
	"github.com/exf1kzz/go-labs-avito/internal/infra/postgres/transaction"
	"github.com/exf1kzz/go-labs-avito/internal/infra/telemetry"
	triptelemetry "github.com/exf1kzz/go-labs-avito/internal/infra/telemetry/trip"
	"github.com/exf1kzz/go-labs-avito/internal/repository/processedcommands"
	createuc "github.com/exf1kzz/go-labs-avito/internal/usecase/trip/create"
	"github.com/exf1kzz/go-labs-avito/internal/usecase/trip/createcommand"
)

func (c *Container) startConsumer(
	ctx context.Context,
	cfg config.Config,
	producer *kafkainfra.RetryingProducer,
	creator *createuc.Usecase,
	manager *transaction.TransactionManager,
	created metric.Int64Counter,
) error {
	consumed, err := c.meterProvider.Meter("trip-service/kafka").Int64Counter("tripgo.commands.consumed")
	if err != nil {
		return fmt.Errorf("create commands consumed counter: %w", err)
	}

	lagReader := kafkainfra.NewLagReader(
		kadm.NewClient(c.kafkaClient),
		cfg.Broker.Consumer.Group,
		cfg.Broker.Consumer.Topic,
	)

	if err := telemetry.RegisterConsumerLag(
		c.meterProvider.Meter("trip-service/kafka"),
		lagReader,
		cfg.Broker.RequestTimeout,
		c.Logger,
	); err != nil {
		return err
	}

	commandUsecase := triptelemetry.NewObservedCreateCommand(
		createcommand.New(
			creator,
			processedcommands.New(manager),
			manager,
		),
		created,
		c.Logger,
	)

	handler := tripcommands.New(
		commandUsecase,
		producer,
		tripcommands.Config{
			DLQTopic:     cfg.Broker.Consumer.DLQTopic,
			QueryTimeout: cfg.Database.QueryTimeout,
		},
		c.tracerProvider.Tracer("trip-service/kafka"),
		consumed,
		c.Logger,
		time.Now,
	)

	consumerConfig := kafkainfra.ConsumerConfig{
		Workers:        cfg.Broker.Consumer.Workers,
		BatchSize:      cfg.Broker.Consumer.BatchSize,
		MessageTimeout: cfg.Broker.Consumer.MessageTimeout,
		RequestTimeout: cfg.Broker.RequestTimeout,
	}

	client, err := kafkainfra.NewConsumerClient(
		cfg.Broker.Brokers,
		cfg.Broker.Consumer.Topic,
		cfg.Broker.Consumer.Group,
		consumerConfig,
	)
	if err != nil {
		return err
	}

	consumer, err := kafkainfra.NewConsumer(client, handler, consumerConfig, c.Logger)
	if err != nil {
		client.CloseAllowingRebalance()
		return err
	}

	consumerCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	c.consumerClient = client
	c.consumerCancel = cancel
	c.consumerDone = make(chan struct{})

	go func() {
		defer close(c.consumerDone)
		consumer.Run(consumerCtx)
	}()

	return nil
}

func (c *Container) StopConsumer() {
	if c.consumerCancel != nil {
		c.consumerCancel()
	}
}

func (c *Container) stopConsumer(ctx context.Context) error {
	if c.consumerCancel == nil {
		return nil
	}

	c.StopConsumer()

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-c.consumerDone
		c.consumerClient.CloseAllowingRebalance()
	}()

	select {
	case <-stopped:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop Kafka consumer: %w", ctx.Err())
	}
}
