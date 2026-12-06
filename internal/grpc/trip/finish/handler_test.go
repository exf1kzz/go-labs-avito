package finish_test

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
	finishgrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/finish"
)

func TestFinishTrip(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	id := uuid.New()

	uc.EXPECT().Execute(gomock.Any(), id).
		Return(domaintrip.Trip{
			ID:     id,
			Status: domaintrip.CompletedStatus,
		}, nil)

	handler := finishgrpc.New(uc, time.Second)

	got, err := handler.FinishTrip(t.Context(), &tripv1.FinishTripRequest{
		TripId: id.String(),
	})

	require.NoError(t, err)
	assert.Equal(t, id.String(), got.GetId())
	assert.Equal(t, tripv1.TripStatus_TRIP_STATUS_COMPLETED, got.GetStatus())
}

func TestFinishTripInvalidRequest(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	handler := finishgrpc.New(uc, time.Second)

	got, err := handler.FinishTrip(t.Context(), &tripv1.FinishTripRequest{
		TripId: "invalid",
	})

	assert.Nil(t, got)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestFinishTripUsecaseErrors(t *testing.T) {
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
			name: "already completed",
			err:  domaintrip.ErrTripCompleted,
			code: codes.FailedPrecondition,
		},
		{
			name: "internal",
			err:  errors.New("database unavailable"),
			code: codes.Internal,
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

			uc.EXPECT().Execute(gomock.Any(), id).Return(domaintrip.Trip{}, tt.err)

			handler := finishgrpc.New(uc, time.Second)

			got, err := handler.FinishTrip(t.Context(), &tripv1.FinishTripRequest{
				TripId: id.String(),
			})

			assert.Nil(t, got)
			assert.Equal(t, tt.code, status.Code(err))
		})
	}
}
