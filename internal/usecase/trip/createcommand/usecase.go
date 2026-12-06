package createcommand

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

type Result struct {
	Trip      domaintrip.Trip
	Duplicate bool
}

type Usecase struct {
	creator    tripCreator
	repository commandRepository
	txManager  txManager
}

func New(
	creator tripCreator,
	repository commandRepository,
	txManager txManager,
) *Usecase {
	return &Usecase{
		creator:    creator,
		repository: repository,
		txManager:  txManager,
	}
}

func (u *Usecase) Execute(
	ctx context.Context,
	commandID uuid.UUID,
	input model.CreateTripInput,
) (Result, error) {
	if commandID == uuid.Nil {
		return Result{}, &domaintrip.ValidationError{
			Field:  "command_id",
			Reason: "must not be empty",
		}
	}

	var result Result

	err := u.txManager.Do(ctx, func(txCtx context.Context) error {
		processed, err := u.repository.LockAndCheck(txCtx, commandID)
		if err != nil {
			return err
		}

		if processed {
			result.Duplicate = true
			return nil
		}

		trip, err := u.creator.Execute(txCtx, input)
		if err != nil {
			return err
		}

		if err := u.repository.Save(txCtx, commandID, trip.ID); err != nil {
			return err
		}

		result.Trip = trip
		return nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("create trip from command: %w", err)
	}

	return result, nil
}
