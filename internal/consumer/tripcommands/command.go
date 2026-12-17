package tripcommands

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

var commandValidator = validator.New(validator.WithRequiredStructEnabled())

type commandPoint struct {
	Latitude  *float64 `json:"latitude" validate:"required"`
	Longitude *float64 `json:"longitude" validate:"required"`
}

type createTripCommand struct {
	CommandID  uuid.UUID     `json:"command_id" validate:"required"`
	UserID     uuid.UUID     `json:"user_id" validate:"required"`
	DriverID   uuid.UUID     `json:"driver_id" validate:"required"`
	StartPoint *commandPoint `json:"start_point" validate:"required"`
	EndPoint   *commandPoint `json:"end_point" validate:"required"`
	Price      *int64        `json:"price" validate:"required"`
	IssuedAt   time.Time     `json:"issued_at" validate:"required"`
}

func decodeCommand(body []byte) (createTripCommand, error) {
	var command createTripCommand

	if err := json.Unmarshal(body, &command); err != nil {
		return createTripCommand{}, fmt.Errorf("decode command: %w", err)
	}

	if err := commandValidator.Struct(command); err != nil {
		return createTripCommand{}, fmt.Errorf("validate command fields: %w", err)
	}

	if _, offset := command.IssuedAt.Zone(); offset != 0 {
		return createTripCommand{}, &domaintrip.ValidationError{
			Field:  "issued_at",
			Reason: "must be in UTC",
		}
	}

	return command, nil
}

func (c createTripCommand) input() model.CreateTripInput {
	return model.CreateTripInput{
		UserID:   c.UserID,
		DriverID: c.DriverID,
		StartPoint: domaintrip.Point{
			Latitude:  *c.StartPoint.Latitude,
			Longitude: *c.StartPoint.Longitude,
		},
		EndPoint: domaintrip.Point{
			Latitude:  *c.EndPoint.Latitude,
			Longitude: *c.EndPoint.Longitude,
		},
		Price: *c.Price,
	}
}
