package create_test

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
	creategrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/create"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

func TestCreateTrip(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)

	id := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()

	input := model.CreateTripInput{
		UserID:     userID,
		DriverID:   driverID,
		StartPoint: domaintrip.Point{Latitude: 55.75, Longitude: 37.61},
		EndPoint:   domaintrip.Point{Latitude: 55.80, Longitude: 37.65},
		Price:      1450,
	}

	uc.EXPECT().Execute(gomock.Any(), input).Return(domaintrip.Trip{ID: id}, nil)

	handler := creategrpc.New(uc, time.Second)

	got, err := handler.CreateTrip(t.Context(), &tripv1.CreateTripRequest{
		UserId:     userID.String(),
		DriverId:   driverID.String(),
		StartPoint: &tripv1.Coordinates{Latitude: 55.75, Longitude: 37.61},
		EndPoint:   &tripv1.Coordinates{Latitude: 55.80, Longitude: 37.65},
		Price:      1450,
	})

	require.NoError(t, err)
	assert.Equal(t, id.String(), got.GetId())
}

func TestCreateTripInvalidRequest(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	handler := creategrpc.New(uc, time.Second)

	got, err := handler.CreateTrip(t.Context(), nil)

	assert.Nil(t, got)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestCreateTripUsecaseErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{
			name: "validation",
			err: &domaintrip.ValidationError{
				Field:  "price",
				Reason: "must not be negative",
			},
			code: codes.InvalidArgument,
		},
		{
			name: "driver busy",
			err:  domaintrip.ErrDriverBusy,
			code: codes.AlreadyExists,
		},
		{
			name: "internal",
			err:  errors.New("database unavailable"),
			code: codes.Internal,
		},
		{
			name: "not found",
			err:  domaintrip.ErrTripNotFound,
			code: codes.NotFound,
		},
		{
			name: "completed",
			err:  domaintrip.ErrTripCompleted,
			code: codes.FailedPrecondition,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockusecase(ctrl)

			uc.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(domaintrip.Trip{}, tt.err)

			handler := creategrpc.New(uc, time.Second)

			got, err := handler.CreateTrip(t.Context(), &tripv1.CreateTripRequest{
				UserId:     uuid.NewString(),
				DriverId:   uuid.NewString(),
				StartPoint: &tripv1.Coordinates{},
				EndPoint:   &tripv1.Coordinates{},
			})

			assert.Nil(t, got)
			assert.Equal(t, tt.code, status.Code(err))
		})
	}
}
