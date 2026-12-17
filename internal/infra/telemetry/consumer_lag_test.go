package telemetry_test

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

	"github.com/exf1kzz/go-labs-avito/internal/infra/telemetry"
)

func TestConsumerLagGauge(t *testing.T) {
	for _, failed := range []bool{false, true} {
		name := "lag observed"
		if failed {
			name = "failed request produces no value"
		}

		t.Run(name, func(t *testing.T) {
			reader := sdkmetric.NewManualReader()
			provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
			t.Cleanup(func() {
				assert.NoError(t, provider.Shutdown(context.Background()))
			})

			var lagErr error
			if failed {
				lagErr = assert.AnError
			}

			source := NewMockconsumerLagReader(gomock.NewController(t))
			source.EXPECT().Lag(gomock.Any()).Return(int64(7), lagErr)

			err := telemetry.RegisterConsumerLag(
				provider.Meter("test"),
				source,
				time.Second,
				slog.New(slog.NewJSONHandler(io.Discard, nil)),
			)
			require.NoError(t, err)

			var data metricdata.ResourceMetrics
			require.NoError(t, reader.Collect(t.Context(), &data))

			if failed {
				assert.Empty(t, data.ScopeMetrics)
				return
			}

			require.Len(t, data.ScopeMetrics, 1)
			measurement := data.ScopeMetrics[0].Metrics[0]
			assert.Equal(t, "tripgo.consumer.lag", measurement.Name)

			gauge, ok := measurement.Data.(metricdata.Gauge[int64])
			require.True(t, ok)
			assert.Equal(t, int64(7), gauge.DataPoints[0].Value)
		})
	}
}
