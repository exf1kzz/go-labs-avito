package transport

import (
	"context"

	tripv1 "github.com/exf1kzz/go-labs-avito/internal/generated/trip/v1"
	creategrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/create"
	finishgrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/finish"
	getgrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/get"
	positioncreategrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/position/create"
	positionlistgrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/position/list"
)

type TripService struct {
	tripv1.UnimplementedTripServiceServer

	createTrip    *creategrpc.Handler
	getTrip       *getgrpc.Handler
	finishTrip    *finishgrpc.Handler
	addPosition   *positioncreategrpc.Handler
	listPositions *positionlistgrpc.Handler
}

func NewTripService(
	createTrip *creategrpc.Handler,
	getTrip *getgrpc.Handler,
	finishTrip *finishgrpc.Handler,
	addPosition *positioncreategrpc.Handler,
	listPositions *positionlistgrpc.Handler,
) *TripService {
	return &TripService{
		createTrip:    createTrip,
		getTrip:       getTrip,
		finishTrip:    finishTrip,
		addPosition:   addPosition,
		listPositions: listPositions,
	}
}

func (s *TripService) CreateTrip(ctx context.Context, request *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	return s.createTrip.CreateTrip(ctx, request)
}

func (s *TripService) GetTrip(ctx context.Context, request *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	return s.getTrip.GetTrip(ctx, request)
}

func (s *TripService) FinishTrip(ctx context.Context, request *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	return s.finishTrip.FinishTrip(ctx, request)
}

func (s *TripService) AddPosition(ctx context.Context, request *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	return s.addPosition.AddPosition(ctx, request)
}

func (s *TripService) ListPositions(ctx context.Context, request *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	return s.listPositions.ListPositions(ctx, request)
}

var _ tripv1.TripServiceServer = (*TripService)(nil)
