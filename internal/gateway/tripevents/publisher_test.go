package tripevents_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/mock/gomock"

	"github.com/exf1kzz/go-labs-avito/internal/gateway/tripevents"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

func TestPublishOutboxEvent(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "success"},
		{name: "producer error", err: assert.AnError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			producer := NewMockproducer(gomock.NewController(t))

			event := model.OutboxEvent{
				ID:          uuid.New(),
				AggregateID: uuid.New(),
				EventType:   "trip.completed",
				Payload:     []byte(`{"event_type":"trip.completed"}`),
			}

			record := &kgo.Record{
				Topic: "trip.events.v1",
				Key:   []byte(event.AggregateID.String()),
				Value: event.Payload,
				Headers: []kgo.RecordHeader{
					{Key: "event_type", Value: []byte(event.EventType)},
					{Key: "event_id", Value: []byte(event.ID.String())},
					{Key: "content-type", Value: []byte("application/json")},
				},
			}

			producer.EXPECT().Publish(gomock.Any(), record).Return(tt.err)

			counter, err := metricnoop.NewMeterProvider().Meter("test").Int64Counter("tripgo.events.published")
			require.NoError(t, err)

			publisher := tripevents.New(
				producer,
				"trip.events.v1",
				counter,
			)

			err = publisher.Publish(t.Context(), event)

			assert.ErrorIs(t, err, tt.err)
		})
	}
}
