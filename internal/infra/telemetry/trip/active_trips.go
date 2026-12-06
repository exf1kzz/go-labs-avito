package trip

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/metric"
)

func RegisterActiveTrips(
	meter metric.Meter,
	repository activeTripsRepository,
	queryTimeout time.Duration,
	logger *slog.Logger,
) error {
	_, err := meter.Int64ObservableGauge(
		"tripgo.trips.active",
		metric.WithInt64Callback(func(ctx context.Context, observer metric.Int64Observer) error {
			queryCtx, cancel := context.WithTimeout(ctx, queryTimeout)
			defer cancel()

			count, err := repository.CountActive(queryCtx)
			if err != nil {
				logger.ErrorContext(ctx, "collect active trips failed", "error", err)
				return nil
			}

			observer.Observe(count)
			return nil
		}),
	)
	if err != nil {
		return fmt.Errorf("create active trips gauge: %w", err)
	}

	return nil
}
