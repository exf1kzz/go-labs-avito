package trip

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"

	"github.com/exf1kzz/go-labs-avito/internal/model"
	"github.com/exf1kzz/go-labs-avito/internal/usecase/trip/createcommand"
)

type ObservedCreateCommand struct {
	next    createCommandUsecase
	created metric.Int64Counter
	logger  *slog.Logger
}

func NewObservedCreateCommand(
	next createCommandUsecase,
	created metric.Int64Counter,
	logger *slog.Logger,
) *ObservedCreateCommand {
	return &ObservedCreateCommand{
		next:    next,
		created: created,
		logger:  logger,
	}
}

func (u *ObservedCreateCommand) Execute(ctx context.Context, commandID uuid.UUID, input model.CreateTripInput) (createcommand.Result, error) {
	result, err := u.next.Execute(ctx, commandID, input)
	if err != nil {
		return result, err
	}

	if !result.Duplicate {
		u.created.Add(ctx, 1)
		u.logger.InfoContext(ctx, "trip created", "trip_id", result.Trip.ID.String())
	}

	return result, nil
}
