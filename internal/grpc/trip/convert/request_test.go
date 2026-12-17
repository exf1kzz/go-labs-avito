package convert_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	tripv1 "github.com/exf1kzz/go-labs-avito/internal/generated/trip/v1"
	"github.com/exf1kzz/go-labs-avito/internal/grpc/trip/convert"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

const Invalid = "invalid"

func TestCreateTripInputFromProto(t *testing.T) {
	userID := uuid.New()
	driverID := uuid.New()

	request := &tripv1.CreateTripRequest{
		UserId:     userID.String(),
		DriverId:   driverID.String(),
		StartPoint: &tripv1.Coordinates{Latitude: 55.75, Longitude: 37.61},
		EndPoint:   &tripv1.Coordinates{Latitude: 55.80, Longitude: 37.65},
		Price:      1450,
	}

	got, err := convert.CreateTripInputFromProto(request)
	require.NoError(t, err)

	assert.Equal(t, model.CreateTripInput{
		UserID:     userID,
		DriverID:   driverID,
		StartPoint: domaintrip.Point{Latitude: 55.75, Longitude: 37.61},
		EndPoint:   domaintrip.Point{Latitude: 55.80, Longitude: 37.65},
		Price:      1450,
	}, got)
}

func TestCreateTripInputFromProtoInvalid(t *testing.T) {
	tests := []struct {
		name      string
		change    func(*tripv1.CreateTripRequest)
		wantField string
	}{
		{
			name:      "invalid user ID",
			change:    func(r *tripv1.CreateTripRequest) { r.UserId = Invalid },
			wantField: "user_id",
		},
		{
			name:      "missing user ID",
			change:    func(r *tripv1.CreateTripRequest) { r.UserId = "" },
			wantField: "user_id",
		},
		{
			name:      "invalid driver ID",
			change:    func(r *tripv1.CreateTripRequest) { r.DriverId = Invalid },
			wantField: "driver_id",
		},
		{
			name:      "missing start point",
			change:    func(r *tripv1.CreateTripRequest) { r.StartPoint = nil },
			wantField: "start_point",
		},
		{
			name:      "missing end point",
			change:    func(r *tripv1.CreateTripRequest) { r.EndPoint = nil },
			wantField: "end_point",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := &tripv1.CreateTripRequest{
				UserId:     uuid.NewString(),
				DriverId:   uuid.NewString(),
				StartPoint: &tripv1.Coordinates{},
				EndPoint:   &tripv1.Coordinates{},
			}
			tt.change(request)

			_, err := convert.CreateTripInputFromProto(request)

			requireValidationField(t, err, tt.wantField)
		})
	}
}

func TestRequestFromProtoNil(t *testing.T) {
	_, createErr := convert.CreateTripInputFromProto(nil)
	requireValidationField(t, createErr, "request")

	_, positionErr := convert.PositionFromProto(nil)
	requireValidationField(t, positionErr, "request")
}

func TestPositionFromProto(t *testing.T) {
	tripID := uuid.New()
	recordedAt := time.Now().UTC()

	got, err := convert.PositionFromProto(&tripv1.AddPositionRequest{
		TripId:      tripID.String(),
		Coordinates: &tripv1.Coordinates{Latitude: 55.75, Longitude: 37.61},
		RecordedAt:  timestamppb.New(recordedAt),
	})
	require.NoError(t, err)

	assert.Equal(t, domaintrip.Position{
		TripID:      tripID,
		Coordinates: domaintrip.Point{Latitude: 55.75, Longitude: 37.61},
		RecordedAt:  recordedAt,
	}, got)
}

func TestPositionFromProtoInvalid(t *testing.T) {
	tests := []struct {
		name      string
		change    func(*tripv1.AddPositionRequest)
		wantField string
	}{
		{
			name:      "invalid trip ID",
			change:    func(r *tripv1.AddPositionRequest) { r.TripId = Invalid },
			wantField: "trip_id",
		},
		{
			name:      "missing coordinates",
			change:    func(r *tripv1.AddPositionRequest) { r.Coordinates = nil },
			wantField: "coordinates",
		},
		{
			name:      "missing timestamp",
			change:    func(r *tripv1.AddPositionRequest) { r.RecordedAt = nil },
			wantField: "recorded_at",
		},
		{
			name: "invalid timestamp",
			change: func(r *tripv1.AddPositionRequest) {
				r.RecordedAt = &timestamppb.Timestamp{Nanos: -1}
			},
			wantField: "recorded_at",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := &tripv1.AddPositionRequest{
				TripId:      uuid.NewString(),
				Coordinates: &tripv1.Coordinates{},
				RecordedAt:  timestamppb.New(time.Time{}),
			}
			tt.change(request)

			_, err := convert.PositionFromProto(request)

			requireValidationField(t, err, tt.wantField)
		})
	}
}

func TestPositionFromProtoZeroValues(t *testing.T) {
	got, err := convert.PositionFromProto(&tripv1.AddPositionRequest{
		TripId:      uuid.NewString(),
		Coordinates: &tripv1.Coordinates{},
		RecordedAt:  timestamppb.New(time.Time{}),
	})
	require.NoError(t, err)

	assert.Equal(t, domaintrip.Point{}, got.Coordinates)
	assert.True(t, got.RecordedAt.IsZero())
}

func TestParseTripID(t *testing.T) {
	id := uuid.New()

	got, err := convert.ParseTripID(id.String())
	require.NoError(t, err)
	assert.Equal(t, id, got)

	_, err = convert.ParseTripID("invalid")
	requireValidationField(t, err, "trip_id")
}

func requireValidationField(t *testing.T, err error, field string) {
	t.Helper()

	var validationErr *domaintrip.ValidationError
	require.ErrorAs(t, err, &validationErr)
	assert.Equal(t, field, validationErr.Field)
}
