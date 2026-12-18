package outbox

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/metric"
)

func RegisterPending(
	meter metric.Meter,
	repository pendingRepository,
	queryTimeout time.Duration,
	logger *slog.Logger,
) error {
	_, err := meter.Int64ObservableGauge(
		"tripgo.outbox.pending",
		metric.WithUnit("{event}"),
		metric.WithInt64Callback(func(ctx context.Context, observer metric.Int64Observer) error {
			queryCtx, cancel := context.WithTimeout(ctx, queryTimeout)
			defer cancel()

			count, err := repository.CountPending(queryCtx)
			if err != nil {
				logger.ErrorContext(ctx, "collect pending outbox events failed",
					"error", err,
				)
				return nil
			}

			observer.Observe(count)
			return nil
		}),
	)
	if err != nil {
		return fmt.Errorf("create pending outbox events gauge: %w", err)
	}

	return nil
}
