package telemetry

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/metric"
)

func RegisterConsumerLag(
	meter metric.Meter,
	reader consumerLagReader,
	requestTimeout time.Duration,
	logger *slog.Logger,
) error {
	_, err := meter.Int64ObservableGauge(
		"tripgo.consumer.lag",
		metric.WithInt64Callback(func(ctx context.Context, observer metric.Int64Observer) error {
			requestCtx, cancel := context.WithTimeout(ctx, requestTimeout)
			defer cancel()

			lag, err := reader.Lag(requestCtx)
			if err != nil {
				logger.WarnContext(ctx, "collect consumer lag failed", "error", err)
				return nil
			}

			observer.Observe(lag)
			return nil
		}),
	)
	if err != nil {
		return fmt.Errorf("create consumer lag gauge: %w", err)
	}

	return nil
}
