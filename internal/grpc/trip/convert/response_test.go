package convert_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	tripv1 "github.com/exf1kzz/go-labs-avito/internal/generated/trip/v1"
	"github.com/exf1kzz/go-labs-avito/internal/grpc/trip/convert"
)

func TestTripToProto(t *testing.T) {
	startedAt := time.Now().UTC()
	finishedAt := startedAt.Add(20 * time.Minute)
	lastPositionAt := startedAt.Add(19 * time.Minute)

	trip := domaintrip.Trip{
		ID:             uuid.New(),
		UserID:         uuid.New(),
		DriverID:       uuid.New(),
		StartPoint:     domaintrip.Point{Latitude: 55.75, Longitude: 37.61},
		EndPoint:       domaintrip.Point{Latitude: 55.80, Longitude: 37.65},
		Price:          1450,
		Status:         domaintrip.CompletedStatus,
		StartedAt:      startedAt,
		FinishedAt:     &finishedAt,
		LastPositionAt: &lastPositionAt,
	}

	want := &tripv1.Trip{
		Id:       trip.ID.String(),
		UserId:   trip.UserID.String(),
		DriverId: trip.DriverID.String(),
		StartPoint: &tripv1.Coordinates{
			Latitude:  55.75,
			Longitude: 37.61,
		},
		EndPoint: &tripv1.Coordinates{
			Latitude:  55.80,
			Longitude: 37.65,
		},
		Price:          1450,
		Status:         tripv1.TripStatus_TRIP_STATUS_COMPLETED,
		StartedAt:      timestamppb.New(startedAt),
		FinishedAt:     timestamppb.New(finishedAt),
		LastPositionAt: timestamppb.New(lastPositionAt),
	}

	got := convert.TripToProto(trip)

	assert.True(t, proto.Equal(want, got), "want %v, got %v", want, got)
}

func TestTripToProtoStatuses(t *testing.T) {
	tests := []struct {
		name   string
		status domaintrip.TripStatus
		want   tripv1.TripStatus
	}{
		{
			name:   "active",
			status: domaintrip.ActiveStatus,
			want:   tripv1.TripStatus_TRIP_STATUS_ACTIVE,
		},
		{
			name:   "completed",
			status: domaintrip.CompletedStatus,
			want:   tripv1.TripStatus_TRIP_STATUS_COMPLETED,
		},
		{
			name:   "unspecified",
			status: "",
			want:   tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convert.TripToProto(domaintrip.Trip{Status: tt.status})

			assert.Equal(t, tt.want, got.GetStatus())
		})
	}
}

func TestTripToProtoAbsentTimes(t *testing.T) {
	got := convert.TripToProto(domaintrip.Trip{})

	assert.Nil(t, got.FinishedAt)
	assert.Nil(t, got.LastPositionAt)

	require.NotNil(t, got.StartedAt)
	require.NoError(t, got.StartedAt.CheckValid())
	assert.True(t, got.StartedAt.AsTime().IsZero())
}

func TestTripToProtoPresentZeroTimes(t *testing.T) {
	zero := time.Time{}

	got := convert.TripToProto(domaintrip.Trip{
		FinishedAt:     &zero,
		LastPositionAt: &zero,
	})

	require.NotNil(t, got.FinishedAt)
	require.NotNil(t, got.LastPositionAt)
	require.NoError(t, got.FinishedAt.CheckValid())
	require.NoError(t, got.LastPositionAt.CheckValid())

	assert.True(t, got.FinishedAt.AsTime().IsZero())
	assert.True(t, got.LastPositionAt.AsTime().IsZero())
}

func TestPositionToProto(t *testing.T) {
	recordedAt := time.Now().UTC()

	position := domaintrip.Position{
		ID:          42,
		TripID:      uuid.New(),
		Coordinates: domaintrip.Point{Latitude: 55.75, Longitude: 37.61},
		RecordedAt:  recordedAt,
	}

	want := &tripv1.Position{
		Id:     42,
		TripId: position.TripID.String(),
		Coordinates: &tripv1.Coordinates{
			Latitude:  55.75,
			Longitude: 37.61,
		},
		RecordedAt: timestamppb.New(recordedAt),
	}

	got := convert.PositionToProto(position)

	assert.True(t, proto.Equal(want, got), "want %v, got %v", want, got)
}
