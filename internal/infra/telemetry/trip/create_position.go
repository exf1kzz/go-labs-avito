package trip

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/metric"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
)

type ObservedCreatePosition struct {
	next   createPositionUsecase
	saved  metric.Int64Counter
	logger *slog.Logger
}

func NewObservedCreatePosition(
	next createPositionUsecase,
	saved metric.Int64Counter,
	logger *slog.Logger,
) *ObservedCreatePosition {
	return &ObservedCreatePosition{
		next:   next,
		saved:  saved,
		logger: logger,
	}
}

func (u *ObservedCreatePosition) Execute(ctx context.Context, position domaintrip.Position) (domaintrip.Position, error) {
	saved, err := u.next.Execute(ctx, position)
	if err != nil {
		return saved, err
	}

	u.saved.Add(ctx, 1)
	u.logger.DebugContext(ctx, "trip position saved", "trip_id", saved.TripID.String())

	return saved, nil
}
