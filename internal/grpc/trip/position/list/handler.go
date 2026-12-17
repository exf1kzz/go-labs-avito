package list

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

func (h *Handler) ListPositions(ctx context.Context, request *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	tripID, err := convert.ParseTripID(request.GetTripId())
	if err != nil {
		return nil, domainerror.From(err)
	}

	queryCtx, cancel := context.WithTimeout(ctx, h.queryTimeout)
	defer cancel()

	positions, err := h.usecase.Execute(queryCtx, tripID)
	if err != nil {
		return nil, domainerror.From(err)
	}

	result := make([]*tripv1.Position, len(positions))
	for i, position := range positions {
		result[i] = convert.PositionToProto(position)
	}

	return &tripv1.ListPositionsResponse{
		Positions: result,
	}, nil
}
