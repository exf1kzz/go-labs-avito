package trip

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
)

type ObservedFinishTrip struct {
	next      finishTripUsecase
	completed metric.Int64Counter
	logger    *slog.Logger
}

func NewObservedFinishTrip(
	next finishTripUsecase,
	completed metric.Int64Counter,
	logger *slog.Logger,
) *ObservedFinishTrip {
	return &ObservedFinishTrip{
		next:      next,
		completed: completed,
		logger:    logger,
	}
}

func (u *ObservedFinishTrip) Execute(ctx context.Context, id uuid.UUID) (domaintrip.Trip, error) {
	trip, err := u.next.Execute(ctx, id)
	if err != nil {
		return trip, err
	}

	u.completed.Add(ctx, 1)
	u.logger.InfoContext(ctx, "trip finished", "trip_id", trip.ID.String())

	return trip, nil
}
