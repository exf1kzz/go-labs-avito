package tripevents_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/mock/gomock"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/gateway/tripevents"
)

func TestPublishTripCompleted(t *testing.T) {
	producer := NewMockproducer(gomock.NewController(t))
	startedAt := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(20 * time.Minute)
	occurredAt := finishedAt.Add(time.Second)

	trip := domaintrip.Trip{
		ID:         uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		Price:      1450,
		Status:     domaintrip.CompletedStatus,
		StartedAt:  startedAt,
		FinishedAt: &finishedAt,
	}

	producer.EXPECT().
		Publish(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, record *kgo.Record) error {
			assert.Equal(t, "trip.events.v1", record.Topic)
			assert.Equal(t, []byte(trip.ID.String()), record.Key)

			var event tripevents.TripCompletedEvent
			require.NoError(t, json.Unmarshal(record.Value, &event))
			assert.NotEqual(t, uuid.Nil, event.EventID)

			assert.Equal(t, tripevents.TripCompletedEvent{
				EventID:    event.EventID,
				EventType:  "trip.completed",
				TripID:     trip.ID,
				UserID:     trip.UserID,
				DriverID:   trip.DriverID,
				Price:      1450,
				StartedAt:  startedAt,
				FinishedAt: finishedAt,
				OccurredAt: occurredAt,
			}, event)

			headers := make(map[string]string)
			for _, header := range record.Headers {
				headers[header.Key] = string(header.Value)
			}
			assert.Equal(t, map[string]string{
				"event_type":   "trip.completed",
				"event_id":     event.EventID.String(),
				"content-type": "application/json",
			}, headers)

			return nil
		})

	counter, err := metricnoop.NewMeterProvider().Meter("test").Int64Counter("tripgo.events.published")
	require.NoError(t, err)

	publisher := tripevents.New(
		producer,
		"trip.events.v1",
		counter,
		func() time.Time { return occurredAt },
	)

	require.NoError(t, publisher.PublishTripCompleted(t.Context(), trip))
}

func TestPublishTripCompletedError(t *testing.T) {
	producer := NewMockproducer(gomock.NewController(t))
	producer.EXPECT().Publish(gomock.Any(), gomock.Any()).Return(assert.AnError)

	counter, err := metricnoop.NewMeterProvider().Meter("test").Int64Counter("tripgo.events.published")
	require.NoError(t, err)

	publisher := tripevents.New(producer, "trip.events.v1", counter, time.Now)
	finishedAt := time.Now().UTC()

	err = publisher.PublishTripCompleted(t.Context(), domaintrip.Trip{
		Status:     domaintrip.CompletedStatus,
		FinishedAt: &finishedAt,
	})

	assert.ErrorIs(t, err, assert.AnError)
}
