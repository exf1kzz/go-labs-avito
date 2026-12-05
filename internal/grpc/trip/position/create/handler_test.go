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
	"google.golang.org/protobuf/types/known/timestamppb"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	tripv1 "github.com/exf1kzz/go-labs-avito/internal/generated/trip/v1"
	positiongrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/position/create"
)

func TestAddPosition(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	tripID := uuid.New()
	recordedAt := time.Now().UTC()

	position := domaintrip.Position{
		TripID:      tripID,
		Coordinates: domaintrip.Point{Latitude: 55.75, Longitude: 37.61},
		RecordedAt:  recordedAt,
	}
	saved := position
	saved.ID = 42

	uc.EXPECT().Execute(gomock.Any(), position).Return(saved, nil)

	handler := positiongrpc.New(uc, time.Second)

	got, err := handler.AddPosition(t.Context(), &tripv1.AddPositionRequest{
		TripId:      tripID.String(),
		Coordinates: &tripv1.Coordinates{Latitude: 55.75, Longitude: 37.61},
		RecordedAt:  timestamppb.New(recordedAt),
	})

	require.NoError(t, err)
	assert.Equal(t, int64(42), got.GetId())
	assert.Equal(t, tripID.String(), got.GetTripId())
}

func TestAddPositionInvalidRequest(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	handler := positiongrpc.New(uc, time.Second)

	got, err := handler.AddPosition(t.Context(), nil)

	assert.Nil(t, got)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestAddPositionUsecaseErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{
			name: "validation",
			err: &domaintrip.ValidationError{
				Field:  "recorded_at",
				Reason: "must not be more than a minute in the future",
			},
			code: codes.InvalidArgument,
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

			uc.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(domaintrip.Position{}, tt.err)

			handler := positiongrpc.New(uc, time.Second)

			got, err := handler.AddPosition(t.Context(), &tripv1.AddPositionRequest{
				TripId:      uuid.NewString(),
				Coordinates: &tripv1.Coordinates{},
				RecordedAt:  timestamppb.New(time.Now().UTC()),
			})

			assert.Nil(t, got)
			assert.Equal(t, tt.code, status.Code(err))
		})
	}
}
