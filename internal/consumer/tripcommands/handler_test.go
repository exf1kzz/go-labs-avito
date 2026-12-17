package tripcommands_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/mock/gomock"

	"github.com/exf1kzz/go-labs-avito/internal/consumer/tripcommands"
	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/model"
	"github.com/exf1kzz/go-labs-avito/internal/usecase/trip/createcommand"
)

const commandJSON = `{
	"command_id": "00000000-0000-4000-8000-000000000001",
	"user_id": "00000000-0000-4000-8000-000000000002",
	"driver_id": "00000000-0000-4000-8000-000000000003",
	"start_point": {"latitude": 0, "longitude": 0},
	"end_point": {"latitude": 0, "longitude": 0},
	"price": 0,
	"issued_at": "2026-12-06T12:00:00Z",
	"future_field": true
}`

func TestHandle(t *testing.T) {
	commandID := uuid.MustParse("00000000-0000-4000-8000-000000000001")
	input := model.CreateTripInput{
		UserID:   uuid.MustParse("00000000-0000-4000-8000-000000000002"),
		DriverID: uuid.MustParse("00000000-0000-4000-8000-000000000003"),
	}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		body       string
		invalid    bool
		duplicate  bool
		usecaseErr error
		dlqErr     error
	}{
		{name: "created"},
		{name: "duplicate", duplicate: true},
		{
			name:       "driver busy",
			usecaseErr: domaintrip.ErrDriverBusy,
		},
		{
			name:    "invalid JSON",
			body:    "{",
			invalid: true,
		},
		{
			name:    "missing price",
			body:    strings.Replace(commandJSON, `"price": 0`, `"price": null`, 1),
			invalid: true,
		},
		{
			name:    "missing coordinate",
			body:    strings.Replace(commandJSON, `"latitude": 0`, `"latitude": null`, 1),
			invalid: true,
		},
		{
			name:    "missing issued at",
			body:    strings.Replace(commandJSON, `"issued_at": "2026-12-06T12:00:00Z"`, `"issued_at": null`, 1),
			invalid: true,
		},
		{
			name:       "DLQ unavailable",
			usecaseErr: assert.AnError,
			dlqErr:     assert.AnError,
		},
		{
			name: "issued at is not UTC",
			body: strings.Replace(
				commandJSON,
				"2026-12-06T12:00:00Z",
				"2026-12-06T15:00:00+03:00",
				1,
			),
			invalid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockcommandUsecase(ctrl)
			producer := NewMockproducer(ctrl)

			body := tt.body
			if body == "" {
				body = commandJSON
			}

			record := &kgo.Record{
				Topic:     "trip.commands.v1",
				Partition: 2,
				Offset:    15,
				Key:       []byte(input.DriverID.String()),
				Value:     []byte(body),
				Headers: []kgo.RecordHeader{
					{Key: "content-type", Value: []byte("application/json")},
					{Key: "custom", Value: []byte("original")},
				},
			}

			if !tt.invalid {
				uc.EXPECT().Execute(gomock.Any(), commandID, input).Return(createcommand.Result{Duplicate: tt.duplicate}, tt.usecaseErr)
			}

			if tt.invalid || tt.usecaseErr != nil {
				reason := "processing_failed"
				if tt.invalid {
					reason = "invalid_message"
				}

				producer.EXPECT().
					Publish(gomock.Any(), gomock.Any()).
					DoAndReturn(func(_ context.Context, dlq *kgo.Record) error {
						assert.Equal(t, "trip.commands.v1.dlq", dlq.Topic)
						assert.Equal(t, record.Key, dlq.Key)
						assert.Equal(t, record.Value, dlq.Value)

						require.Len(t, dlq.Headers, len(record.Headers)+6)
						assert.Equal(t, record.Headers, dlq.Headers[:len(record.Headers)])

						headers := make(map[string]string)
						for _, header := range dlq.Headers[len(record.Headers):] {
							headers[header.Key] = string(header.Value)
						}

						assert.NotEmpty(t, headers["dlq.error"])
						delete(headers, "dlq.error")

						assert.Equal(t, map[string]string{
							"dlq.reason":             reason,
							"dlq.original_topic":     record.Topic,
							"dlq.original_partition": "2",
							"dlq.original_offset":    "15",
							"dlq.occurred_at":        now.Format(time.RFC3339Nano),
						}, headers)

						return tt.dlqErr
					})
			}

			consumed, err := metricnoop.NewMeterProvider().Meter("test").Int64Counter("tripgo.commands.consumed")
			require.NoError(t, err)

			handler := tripcommands.New(
				uc,
				producer,
				tripcommands.Config{
					DLQTopic:     "trip.commands.v1.dlq",
					QueryTimeout: time.Second,
				},
				tracenoop.NewTracerProvider().Tracer("test"),
				consumed,
				slog.New(slog.NewJSONHandler(io.Discard, nil)),
				func() time.Time { return now },
			)

			err = handler.Handle(t.Context(), record)
			assert.ErrorIs(t, err, tt.dlqErr)
		})
	}
}
