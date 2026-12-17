package tripcommands

import (
	"context"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/exf1kzz/go-labs-avito/internal/model"
	"github.com/exf1kzz/go-labs-avito/internal/usecase/trip/createcommand"
)

//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=tripcommands_test
type commandUsecase interface {
	Execute(
		ctx context.Context,
		commandID uuid.UUID,
		input model.CreateTripInput,
	) (createcommand.Result, error)
}

type producer interface {
	Publish(ctx context.Context, record *kgo.Record) error
}
