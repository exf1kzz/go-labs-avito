package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

type ConsumerConfig struct {
	Workers        int
	BatchSize      int
	MessageTimeout time.Duration
	RequestTimeout time.Duration
}

func (c ConsumerConfig) validate() error {
	if c.Workers <= 0 || c.BatchSize <= 0 {
		return fmt.Errorf("consumer workers and batch size must be positive")
	}

	if c.MessageTimeout <= 0 || c.RequestTimeout <= 0 {
		return fmt.Errorf("consumer timeouts must be positive")
	}

	return nil
}

type Consumer struct {
	client  consumerClient
	handler messageHandler
	config  ConsumerConfig
	logger  *slog.Logger
}

func NewConsumer(
	client consumerClient,
	handler messageHandler,
	config ConsumerConfig,
	logger *slog.Logger,
) (*Consumer, error) {
	if err := config.validate(); err != nil {
		return nil, err
	}

	return &Consumer{
		client:  client,
		handler: handler,
		config:  config,
		logger:  logger,
	}, nil
}

func (c *Consumer) Run(ctx context.Context) {
	c.logger.InfoContext(ctx, "Kafka consumer started")
	defer c.logger.InfoContext(ctx, "Kafka consumer stopped")
	defer c.client.AllowRebalance()

	for ctx.Err() == nil {
		pollCtx, cancel := context.WithTimeout(ctx, c.config.RequestTimeout)
		fetches := c.client.PollRecords(pollCtx, c.config.BatchSize)
		cancel()

		if fetches.IsClientClosed() {
			return
		}

		fetchFailed := c.logFetchErrors(ctx, fetches)
		processingFailed := c.processBatch(ctx, fetches)
		c.client.AllowRebalance()

		if fetchFailed || processingFailed {
			timer := time.NewTimer(c.config.RequestTimeout)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}
}

func (c *Consumer) logFetchErrors(ctx context.Context, fetches kgo.Fetches) bool {
	failed := false

	for _, fetchErr := range fetches.Errors() {
		if errors.Is(fetchErr.Err, context.Canceled) ||
			errors.Is(fetchErr.Err, context.DeadlineExceeded) {
			continue
		}

		failed = true
		c.logger.WarnContext(ctx, "fetch Kafka messages failed",
			"topic", fetchErr.Topic,
			"partition", fetchErr.Partition,
			"error", fetchErr.Err,
		)
	}

	return failed
}

func (c *Consumer) processBatch(ctx context.Context, fetches kgo.Fetches) bool {
	partitions := make(map[string][]*kgo.Record)

	fetches.EachRecord(func(record *kgo.Record) {
		key := fmt.Sprintf("%s/%d", record.Topic, record.Partition)
		partitions[key] = append(partitions[key], record)
	})

	jobs := make(chan []*kgo.Record)
	failed := make(chan *kgo.Record, len(partitions))

	var workers sync.WaitGroup
	for range min(c.config.Workers, len(partitions)) {
		workers.Go(func() {
			for records := range jobs {
				if record := c.processPartition(ctx, records); record != nil {
					failed <- record
				}
			}
		})
	}

	for _, records := range partitions {
		jobs <- records
	}
	close(jobs)

	workers.Wait()
	close(failed)

	offsets := make(map[string]map[int32]kgo.EpochOffset)
	for record := range failed {
		if offsets[record.Topic] == nil {
			offsets[record.Topic] = make(map[int32]kgo.EpochOffset)
		}

		offsets[record.Topic][record.Partition] = kgo.EpochOffset{
			Epoch:  record.LeaderEpoch,
			Offset: record.Offset,
		}
	}

	if len(offsets) == 0 {
		return false
	}

	c.client.SetOffsets(offsets)
	return true
}

func (c *Consumer) processPartition(
	ctx context.Context,
	records []*kgo.Record,
) *kgo.Record {
	for _, record := range records {
		if ctx.Err() != nil {
			return record
		}

		if err := c.processRecord(ctx, record); err != nil {
			c.logger.ErrorContext(ctx, "process Kafka message failed",
				"topic", record.Topic,
				"partition", record.Partition,
				"offset", record.Offset,
				"error", err,
			)
			return record
		}
	}

	return nil
}

func (c *Consumer) processRecord(ctx context.Context, record *kgo.Record) error {
	messageCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		c.config.MessageTimeout,
	)
	defer cancel()

	if err := c.handler.Handle(messageCtx, record); err != nil {
		return fmt.Errorf("handle message: %w", err)
	}

	commitCtx, commitCancel := context.WithTimeout(
		messageCtx,
		c.config.RequestTimeout,
	)
	defer commitCancel()

	if err := c.client.CommitRecords(commitCtx, record); err != nil {
		return fmt.Errorf("commit message offset: %w", err)
	}

	return nil
}
