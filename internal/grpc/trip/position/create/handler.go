package create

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

func (h *Handler) AddPosition(ctx context.Context, request *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	position, err := convert.PositionFromProto(request)
	if err != nil {
		return nil, domainerror.From(err)
	}

	queryCtx, cancel := context.WithTimeout(ctx, h.queryTimeout)
	defer cancel()

	saved, err := h.usecase.Execute(queryCtx, position)
	if err != nil {
		return nil, domainerror.From(err)
	}

	return convert.PositionToProto(saved), nil
}
