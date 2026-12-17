package get_test

import (
	"errors"
	"fmt"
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
	getgrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/get"
)

func TestGetTrip(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	id := uuid.New()

	uc.EXPECT().Execute(gomock.Any(), id).Return(domaintrip.Trip{ID: id}, nil)

	handler := getgrpc.New(uc, time.Second)

	got, err := handler.GetTrip(t.Context(), &tripv1.GetTripRequest{
		TripId: id.String(),
	})

	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, id.String(), got.Id)
}

func TestGetTripInvalidRequest(t *testing.T) {
	tests := []struct {
		name    string
		request *tripv1.GetTripRequest
	}{
		{
			name:    "nil request",
			request: nil,
		},
		{
			name:    "missing trip ID",
			request: &tripv1.GetTripRequest{},
		},
		{
			name: "invalid trip ID",
			request: &tripv1.GetTripRequest{
				TripId: "invalid",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockusecase(ctrl)
			handler := getgrpc.New(uc, time.Second)

			got, err := handler.GetTrip(t.Context(), tt.request)

			assert.Nil(t, got)
			require.Error(t, err)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}
}

func TestGetTripUsecaseErrors(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode codes.Code
	}{
		{
			name: "validation",
			err: &domaintrip.ValidationError{
				Field:  "trip_id",
				Reason: "is invalid",
			},
			wantCode: codes.InvalidArgument,
		},
		{
			name:     "not found",
			err:      domaintrip.ErrTripNotFound,
			wantCode: codes.NotFound,
		},
		{
			name:     "completed",
			err:      domaintrip.ErrTripCompleted,
			wantCode: codes.FailedPrecondition,
		},
		{
			name:     "driver busy",
			err:      domaintrip.ErrDriverBusy,
			wantCode: codes.AlreadyExists,
		},
		{
			name:     "internal",
			err:      errors.New("secret database detail"),
			wantCode: codes.Internal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockusecase(ctrl)
			id := uuid.New()

			uc.EXPECT().Execute(gomock.Any(), id).Return(domaintrip.Trip{}, fmt.Errorf("get trip: %w", tt.err))

			handler := getgrpc.New(uc, time.Second)

			got, err := handler.GetTrip(t.Context(), &tripv1.GetTripRequest{
				TripId: id.String(),
			})

			assert.Nil(t, got)
			assert.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}
