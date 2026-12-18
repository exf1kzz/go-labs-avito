package tripevents

import (
	"context"
	"fmt"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/exf1kzz/go-labs-avito/internal/model"
)

type Publisher struct {
	producer  producer
	topic     string
	published metric.Int64Counter
}

func New(
	producer producer,
	topic string,
	published metric.Int64Counter,
) *Publisher {
	return &Publisher{
		producer:  producer,
		topic:     topic,
		published: published,
	}
}

func (p *Publisher) Publish(ctx context.Context, event model.OutboxEvent) (err error) {
	defer func() {
		result := "ok"
		if err != nil {
			result = "error"
		}

		p.published.Add(ctx, 1, metric.WithAttributes(
			attribute.String("event_type", event.EventType),
			attribute.String("result", result),
		))
	}()

	record := &kgo.Record{
		Topic: p.topic,
		Key:   []byte(event.AggregateID.String()),
		Value: event.Payload,
		Headers: []kgo.RecordHeader{
			{Key: "event_type", Value: []byte(event.EventType)},
			{Key: "event_id", Value: []byte(event.ID.String())},
			{Key: "content-type", Value: []byte("application/json")},
		},
	}

	if err := p.producer.Publish(ctx, record); err != nil {
		return fmt.Errorf("publish outbox event: %w", err)
	}

	return nil
}
