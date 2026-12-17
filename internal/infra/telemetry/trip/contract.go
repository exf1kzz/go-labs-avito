package trip

import (
	"context"

	"github.com/google/uuid"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/model"
	"github.com/exf1kzz/go-labs-avito/internal/usecase/trip/createcommand"
)

//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=trip_test
type createTripUsecase interface {
	Execute(context.Context, model.CreateTripInput) (domaintrip.Trip, error)
}

type finishTripUsecase interface {
	Execute(context.Context, uuid.UUID) (domaintrip.Trip, error)
}

type createPositionUsecase interface {
	Execute(context.Context, domaintrip.Position) (domaintrip.Position, error)
}

type activeTripsRepository interface {
	CountActive(context.Context) (int64, error)
}

type createCommandUsecase interface {
	Execute(context.Context, uuid.UUID, model.CreateTripInput) (createcommand.Result, error)
}
