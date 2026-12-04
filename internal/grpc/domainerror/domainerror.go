package domainerror

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
)

func From(err error) error {
	if err == nil {
		return nil
	}

	var validationErr *domaintrip.ValidationError

	switch {
	case errors.As(err, &validationErr):
		return status.Error(codes.InvalidArgument, validationErr.Error())
	case errors.Is(err, domaintrip.ErrTripNotFound):
		return status.Error(codes.NotFound, "Trip was not found")
	case errors.Is(err, domaintrip.ErrTripCompleted):
		return status.Error(
			codes.FailedPrecondition,
			"Operation is not allowed for a completed trip",
		)
	case errors.Is(err, domaintrip.ErrDriverBusy):
		return status.Error(
			codes.AlreadyExists,
			"Driver already has an active trip",
		)
	default:
		return status.Error(codes.Internal, "Internal server error")
	}
}
