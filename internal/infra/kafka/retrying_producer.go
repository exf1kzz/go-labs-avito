package kafka

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
)

type RetryingProducer struct {
	next        recordPublisher
	retrier     *retry.Retrier
	taskTimeout time.Duration
}

func NewRetryingProducer(
	next recordPublisher,
	retrier *retry.Retrier,
	taskTimeout time.Duration,
) *RetryingProducer {
	return &RetryingProducer{
		next:        next,
		retrier:     retrier,
		taskTimeout: taskTimeout,
	}
}

func (p *RetryingProducer) Publish(ctx context.Context, record *kgo.Record) error {
	ctx, cancel := context.WithTimeout(ctx, p.taskTimeout)
	defer cancel()

	err := p.retrier.Do(ctx, func(attemptCtx context.Context) error {
		attempt := cloneRecord(record)
		return p.next.Publish(attemptCtx, attempt)
	})
	if err != nil {
		return fmt.Errorf("publish with retries: %w", err)
	}

	return nil
}

func cloneRecord(record *kgo.Record) *kgo.Record {
	cloned := &kgo.Record{
		Topic:     record.Topic,
		Partition: record.Partition,
		Timestamp: record.Timestamp,
		Key:       bytes.Clone(record.Key),
		Value:     bytes.Clone(record.Value),
		Headers:   make([]kgo.RecordHeader, len(record.Headers)),
	}

	for i, header := range record.Headers {
		cloned.Headers[i] = kgo.RecordHeader{
			Key:   header.Key,
			Value: bytes.Clone(header.Value),
		}
	}

	return cloned
}
