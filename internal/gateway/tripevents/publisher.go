package tripevents

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
)

type Publisher struct {
	producer  producer
	topic     string
	published metric.Int64Counter
	now       func() time.Time
}

func New(
	producer producer,
	topic string,
	published metric.Int64Counter,
	now func() time.Time,
) *Publisher {
	return &Publisher{
		producer:  producer,
		topic:     topic,
		published: published,
		now:       now,
	}
}

func (p *Publisher) PublishTripCompleted(ctx context.Context, trip domaintrip.Trip) (err error) {
	defer func() {
		result := "ok"
		if err != nil {
			result = "error"
		}

		p.published.Add(ctx, 1, metric.WithAttributes(
			attribute.String("event_type", completedEventType),
			attribute.String("result", result),
		))
	}()

	if trip.Status != domaintrip.CompletedStatus || trip.FinishedAt == nil {
		return fmt.Errorf("publish trip completed: trip is not completed")
	}

	event := TripCompletedEvent{
		EventID:    uuid.New(),
		EventType:  completedEventType,
		TripID:     trip.ID,
		UserID:     trip.UserID,
		DriverID:   trip.DriverID,
		Price:      trip.Price,
		StartedAt:  trip.StartedAt.UTC(),
		FinishedAt: trip.FinishedAt.UTC(),
		OccurredAt: p.now().UTC(),
	}

	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode trip completed event: %w", err)
	}

	record := &kgo.Record{
		Topic: p.topic,
		Key:   []byte(trip.ID.String()),
		Value: body,
		Headers: []kgo.RecordHeader{
			{Key: "event_type", Value: []byte(event.EventType)},
			{Key: "event_id", Value: []byte(event.EventID.String())},
			{Key: "content-type", Value: []byte("application/json")},
		},
	}

	if err := p.producer.Publish(ctx, record); err != nil {
		return fmt.Errorf("publish trip completed event: %w", err)
	}

	return nil
}
