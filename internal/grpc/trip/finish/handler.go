package finish

import (
	"context"
	"time"

	tripv1 "github.com/exf1kzz/go-labs-avito/internal/generated/trip/v1"
	"github.com/exf1kzz/go-labs-avito/internal/grpc/domainerror"
	"github.com/exf1kzz/go-labs-avito/internal/grpc/trip/convert"
)

type Handler struct {
	usecase      usecase
	queryTimeout time.Duration
}

func New(usecase usecase, queryTimeout time.Duration) *Handler {
	return &Handler{
		usecase:      usecase,
		queryTimeout: queryTimeout,
	}
}

func (h *Handler) FinishTrip(ctx context.Context, request *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	id, err := convert.ParseTripID(request.GetTripId())
	if err != nil {
		return nil, domainerror.From(err)
	}

	queryCtx, cancel := context.WithTimeout(ctx, h.queryTimeout)
	defer cancel()

	trip, err := h.usecase.Execute(queryCtx, id)
	if err != nil {
		return nil, domainerror.From(err)
	}

	return convert.TripToProto(trip), nil
}
