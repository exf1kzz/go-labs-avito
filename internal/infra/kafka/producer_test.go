package kafka_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/goleak"
	"go.uber.org/mock/gomock"

	"github.com/exf1kzz/go-labs-avito/internal/infra/kafka"
)

const testEventsTopic = "trip.events.v1"

func TestProducerPublish(t *testing.T) {
	provider := sdktrace.NewTracerProvider()
	t.Cleanup(func() {
		assert.NoError(t, provider.Shutdown(context.Background()))
	})

	duration, err := metricnoop.NewMeterProvider().Meter("test").Float64Histogram("messaging.publish.duration")
	require.NoError(t, err)

	tests := []struct {
		name string
		err  error
	}{
		{name: "success"},
		{name: "broker error", err: assert.AnError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewMockproducerClient(gomock.NewController(t))
			record := &kgo.Record{
				Topic: testEventsTopic,
				Headers: []kgo.RecordHeader{
					{Key: "content-type", Value: []byte("application/json")},
				},
			}

			client.EXPECT().
				TryProduce(gomock.Any(), record, gomock.Any()).
				Do(func(
					_ context.Context,
					record *kgo.Record,
					promise func(*kgo.Record, error),
				) {
					headers := make(map[string]string)
					for _, header := range record.Headers {
						headers[header.Key] = string(header.Value)
					}
					assert.Equal(t, "application/json", headers["content-type"])
					assert.NotEmpty(t, headers["traceparent"])

					promise(record, tt.err)
				})

			producer := kafka.NewProducer(
				client,
				time.Second,
				provider.Tracer("test"),
				duration,
			)

			err := producer.Publish(t.Context(), record)
			assert.ErrorIs(t, err, tt.err)
		})
	}
}

func TestProducerPublishCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	client := NewMockproducerClient(gomock.NewController(t))
	client.EXPECT().
		TryProduce(gomock.Any(), gomock.Any(), gomock.Any()).
		Do(func(context.Context, *kgo.Record, func(*kgo.Record, error)) {
			cancel()
		})

	duration, err := metricnoop.NewMeterProvider().Meter("test").Float64Histogram("messaging.publish.duration")
	require.NoError(t, err)

	producer := kafka.NewProducer(
		client,
		time.Second,
		tracenoop.NewTracerProvider().Tracer("test"),
		duration,
	)

	err = producer.Publish(ctx, &kgo.Record{Topic: testEventsTopic})
	assert.ErrorIs(t, err, context.Canceled)
}

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
