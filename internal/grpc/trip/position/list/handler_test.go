package list_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	tripv1 "github.com/exf1kzz/go-labs-avito/internal/generated/trip/v1"
	listgrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/position/list"
)

func TestListPositions(t *testing.T) {
	tests := []struct {
		name      string
		positions []domaintrip.Position
		wantIDs   []int64
	}{
		{
			name:    "empty route",
			wantIDs: []int64{},
		},
		{
			name: "positions preserve order",
			positions: []domaintrip.Position{
				{ID: 20},
				{ID: 10},
			},
			wantIDs: []int64{20, 10},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockusecase(ctrl)
			id := uuid.New()

			uc.EXPECT().Execute(gomock.Any(), id).Return(tt.positions, nil)

			handler := listgrpc.New(uc, time.Second)

			got, err := handler.ListPositions(t.Context(), &tripv1.ListPositionsRequest{
				TripId: id.String(),
			})
			require.NoError(t, err)
			require.NotNil(t, got)

			ids := make([]int64, len(got.Positions))
			for i, position := range got.Positions {
				ids[i] = position.GetId()
			}

			assert.Equal(t, tt.wantIDs, ids)
		})
	}
}

func TestListPositionsInvalidRequest(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	handler := listgrpc.New(uc, time.Second)

	got, err := handler.ListPositions(t.Context(), nil)

	assert.Nil(t, got)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestListPositionsUsecaseErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{
			name: "not found",
			err:  domaintrip.ErrTripNotFound,
			code: codes.NotFound,
		},
		{
			name: "internal",
			err:  errors.New("database unavailable"),
			code: codes.Internal,
		},
		{
			name: "completed",
			err:  domaintrip.ErrTripCompleted,
			code: codes.FailedPrecondition,
		},
		{
			name: "driver busy",
			err:  domaintrip.ErrDriverBusy,
			code: codes.AlreadyExists,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockusecase(ctrl)
			id := uuid.New()

			uc.EXPECT().Execute(gomock.Any(), id).Return(nil, tt.err)

			handler := listgrpc.New(uc, time.Second)

			got, err := handler.ListPositions(t.Context(), &tripv1.ListPositionsRequest{
				TripId: id.String(),
			})

			assert.Nil(t, got)
			assert.Equal(t, tt.code, status.Code(err))
		})
	}
}
