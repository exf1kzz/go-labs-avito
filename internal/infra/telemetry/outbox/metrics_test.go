package outbox_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/mock/gomock"

	outboxtelemetry "github.com/exf1kzz/go-labs-avito/internal/infra/telemetry/outbox"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

func newTestMeter(t *testing.T) (metric.Meter, *sdkmetric.ManualReader) {
	t.Helper()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	t.Cleanup(func() {
		assert.NoError(t, provider.Shutdown(context.Background()))
	})

	return provider.Meter("test"), reader
}

func TestPendingGauge(t *testing.T) {
	meter, reader := newTestMeter(t)
	repository := NewMockpendingRepository(gomock.NewController(t))

	repository.EXPECT().CountPending(gomock.Any()).Return(int64(3), nil)

	err := outboxtelemetry.RegisterPending(
		meter,
		repository,
		time.Second,
		slog.New(slog.NewJSONHandler(io.Discard, nil)),
	)
	require.NoError(t, err)

	var data metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &data))
	require.Len(t, data.ScopeMetrics, 1)
	require.Len(t, data.ScopeMetrics[0].Metrics, 1)

	measurement := data.ScopeMetrics[0].Metrics[0]
	assert.Equal(t, "tripgo.outbox.pending", measurement.Name)

	gauge, ok := measurement.Data.(metricdata.Gauge[int64])
	require.True(t, ok)
	require.Len(t, gauge.DataPoints, 1)
	assert.Equal(t, int64(3), gauge.DataPoints[0].Value)
}

func TestObservedPublisherMetrics(t *testing.T) {
	meter, reader := newTestMeter(t)

	published, err := meter.Int64Counter("tripgo.outbox.published")
	require.NoError(t, err)

	age, err := meter.Float64Histogram(
		"tripgo.outbox.age",
		metric.WithUnit("s"),
	)
	require.NoError(t, err)

	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	event := model.OutboxEvent{
		ID:        uuid.New(),
		CreatedAt: now.Add(-5 * time.Second),
	}

	next := NewMockeventPublisher(gomock.NewController(t))
	gomock.InOrder(
		next.EXPECT().Publish(gomock.Any(), event).Return(nil),
		next.EXPECT().Publish(gomock.Any(), event).Return(assert.AnError),
	)

	publisher := outboxtelemetry.NewObservedPublisher(
		next,
		published,
		age,
		func() time.Time { return now },
	)

	require.NoError(t, publisher.Publish(t.Context(), event))
	require.ErrorIs(t, publisher.Publish(t.Context(), event), assert.AnError)

	var data metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &data))
	require.Len(t, data.ScopeMetrics, 1)

	measurements := make(map[string]metricdata.Metrics)
	for _, measurement := range data.ScopeMetrics[0].Metrics {
		measurements[measurement.Name] = measurement
	}

	sum, ok := measurements["tripgo.outbox.published"].Data.(metricdata.Sum[int64])
	require.True(t, ok)

	results := make(map[string]int64)
	for _, point := range sum.DataPoints {
		result, _ := point.Attributes.Value("result")
		results[result.AsString()] = point.Value
	}
	assert.Equal(t, map[string]int64{
		"ok":    1,
		"error": 1,
	}, results)

	histogram, ok := measurements["tripgo.outbox.age"].Data.(metricdata.Histogram[float64])
	require.True(t, ok)
	require.Len(t, histogram.DataPoints, 1)
	assert.Equal(t, uint64(1), histogram.DataPoints[0].Count)
	assert.Equal(t, float64(5), histogram.DataPoints[0].Sum)
}
