package createcommand

import (
	"context"

	"github.com/google/uuid"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=createcommand_test
type tripCreator interface {
	Execute(ctx context.Context, input model.CreateTripInput) (domaintrip.Trip, error)
}

type commandRepository interface {
	LockAndCheck(ctx context.Context, commandID uuid.UUID) (bool, error)
	Save(ctx context.Context, commandID, tripID uuid.UUID) error
}

type txManager interface {
	Do(ctx context.Context, fn func(context.Context) error) error
}
