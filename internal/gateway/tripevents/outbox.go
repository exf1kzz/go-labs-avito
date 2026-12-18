package tripevents

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

type OutboxWriter struct {
	repository outboxRepository
	now        func() time.Time
}

func NewOutboxWriter(
	repository outboxRepository,
	now func() time.Time,
) *OutboxWriter {
	return &OutboxWriter{
		repository: repository,
		now:        now,
	}
}

func (w *OutboxWriter) RecordTripCompleted(ctx context.Context, trip domaintrip.Trip) error {
	if trip.Status != domaintrip.CompletedStatus || trip.FinishedAt == nil {
		return fmt.Errorf("record trip completed: trip is not completed")
	}

	occurredAt := w.now().UTC()

	event := TripCompletedEvent{
		EventID:    uuid.New(),
		EventType:  completedEventType,
		TripID:     trip.ID,
		UserID:     trip.UserID,
		DriverID:   trip.DriverID,
		Price:      trip.Price,
		StartedAt:  trip.StartedAt.UTC(),
		FinishedAt: trip.FinishedAt.UTC(),
		OccurredAt: occurredAt,
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode trip completed event: %w", err)
	}

	err = w.repository.Save(ctx, model.OutboxEvent{
		ID:            event.EventID,
		AggregateType: "trip",
		AggregateID:   trip.ID,
		EventType:     event.EventType,
		Payload:       payload,
		CreatedAt:     occurredAt,
	})
	if err != nil {
		return fmt.Errorf("record trip completed event: %w", err)
	}

	return nil
}
