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
)

func TestObservedFinishAndPosition(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() {
		assert.NoError(t, provider.Shutdown(context.Background()))
	})

	meter := provider.Meter("test")
	completed, err := meter.Int64Counter("tripgo.trips.completed")
	require.NoError(t, err)
	saved, err := meter.Int64Counter("tripgo.positions.saved")
	require.NoError(t, err)

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	ctrl := gomock.NewController(t)
	id := uuid.New()

	finish := NewMockfinishTripUsecase(ctrl)
	finish.EXPECT().Execute(gomock.Any(), id).Return(domaintrip.Trip{ID: id}, nil)
	finish.EXPECT().Execute(gomock.Any(), id).Return(domaintrip.Trip{}, assert.AnError)

	observedFinish := triptelemetry.NewObservedFinishTrip(finish, completed, logger)

	trip, err := observedFinish.Execute(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, id, trip.ID)

	_, err = observedFinish.Execute(t.Context(), id)
	assert.ErrorIs(t, err, assert.AnError)

	position := domaintrip.Position{TripID: id}
	savedPosition := position
	savedPosition.ID = 42

	createPosition := NewMockcreatePositionUsecase(ctrl)
	createPosition.EXPECT().Execute(gomock.Any(), position).Return(savedPosition, nil)
	createPosition.EXPECT().Execute(gomock.Any(), position).Return(domaintrip.Position{}, assert.AnError)

	observedPosition := triptelemetry.NewObservedCreatePosition(createPosition, saved, logger)

	got, err := observedPosition.Execute(t.Context(), position)
	require.NoError(t, err)
	assert.Equal(t, savedPosition, got)

	_, err = observedPosition.Execute(t.Context(), position)
	assert.ErrorIs(t, err, assert.AnError)

	var data metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &data))
	require.Len(t, data.ScopeMetrics, 1)
	require.Len(t, data.ScopeMetrics[0].Metrics, 2)

	for _, measurement := range data.ScopeMetrics[0].Metrics {
		sum, ok := measurement.Data.(metricdata.Sum[int64])
		require.True(t, ok)
		require.Len(t, sum.DataPoints, 1)
		assert.Equal(t, int64(1), sum.DataPoints[0].Value, measurement.Name)
	}

	assert.Equal(t, 1, strings.Count(logs.String(), "trip finished"))
	assert.Equal(t, 1, strings.Count(logs.String(), "trip position saved"))
}
