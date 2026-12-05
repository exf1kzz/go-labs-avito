package trip_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/mock/gomock"

	triptelemetry "github.com/exf1kzz/go-labs-avito/internal/infra/telemetry/trip"
)

func TestActiveTripsGauge(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() {
		assert.NoError(t, provider.Shutdown(context.Background()))
	})

	repository := NewMockactiveTripsRepository(gomock.NewController(t))
	repository.EXPECT().CountActive(gomock.Any()).Return(int64(3), nil)

	err := triptelemetry.RegisterActiveTrips(
		provider.Meter("test"),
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
	assert.Equal(t, "tripgo.trips.active", measurement.Name)

	gauge, ok := measurement.Data.(metricdata.Gauge[int64])
	require.True(t, ok)
	require.Len(t, gauge.DataPoints, 1)
	assert.Equal(t, int64(3), gauge.DataPoints[0].Value)
}
