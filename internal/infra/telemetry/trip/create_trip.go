package trip

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/metric"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

type ObservedCreateTrip struct {
	next    createTripUsecase
	created metric.Int64Counter
	logger  *slog.Logger
}

func NewObservedCreateTrip(
	next createTripUsecase,
	created metric.Int64Counter,
	logger *slog.Logger,
) *ObservedCreateTrip {
	return &ObservedCreateTrip{
		next:    next,
		created: created,
		logger:  logger,
	}
}

func (u *ObservedCreateTrip) Execute(ctx context.Context, input model.CreateTripInput) (domaintrip.Trip, error) {
	trip, err := u.next.Execute(ctx, input)
	if err != nil {
		return trip, err
	}

	u.created.Add(ctx, 1)
	u.logger.InfoContext(ctx, "trip created", "trip_id", trip.ID.String())

	return trip, nil
}
