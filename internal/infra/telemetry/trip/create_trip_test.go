package trip_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/mock/gomock"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	triptelemetry "github.com/exf1kzz/go-labs-avito/internal/infra/telemetry/trip"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

func TestObservedCreateTrip(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() {
		assert.NoError(t, provider.Shutdown(context.Background()))
	})

	counter, err := provider.Meter("test").Int64Counter("tripgo.trips.created")
	require.NoError(t, err)

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	ctrl := gomock.NewController(t)
	uc := NewMockcreateTripUsecase(ctrl)
	input := model.CreateTripInput{}
	trip := domaintrip.Trip{ID: uuid.New()}

	uc.EXPECT().Execute(gomock.Any(), input).Return(trip, nil)
	uc.EXPECT().Execute(gomock.Any(), input).Return(domaintrip.Trip{}, assert.AnError)

	observed := triptelemetry.NewObservedCreateTrip(uc, counter, logger)

	got, err := observed.Execute(t.Context(), input)
	require.NoError(t, err)
	assert.Equal(t, trip, got)

	_, err = observed.Execute(t.Context(), input)
	assert.ErrorIs(t, err, assert.AnError)

	var data metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &data))
	require.Len(t, data.ScopeMetrics, 1)
	require.Len(t, data.ScopeMetrics[0].Metrics, 1)

	sum, ok := data.ScopeMetrics[0].Metrics[0].Data.(metricdata.Sum[int64])
	require.True(t, ok)
	require.Len(t, sum.DataPoints, 1)

	assert.Equal(t, int64(1), sum.DataPoints[0].Value)
	assert.Equal(t, 1, strings.Count(logs.String(), "trip created"))
}
