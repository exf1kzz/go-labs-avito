package convert

import (
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	tripv1 "github.com/exf1kzz/go-labs-avito/internal/generated/trip/v1"
	"github.com/exf1kzz/go-labs-avito/internal/model"
)

func CreateTripInputFromProto(request *tripv1.CreateTripRequest) (model.CreateTripInput, error) {
	if request == nil {
		return model.CreateTripInput{}, invalidField("request", "is required")
	}

	userID, err := uuidFromProto(request.UserId, "user_id")
	if err != nil {
		return model.CreateTripInput{}, err
	}

	driverID, err := uuidFromProto(request.DriverId, "driver_id")
	if err != nil {
		return model.CreateTripInput{}, err
	}

	startPoint, err := pointFromProto(request.StartPoint, "start_point")
	if err != nil {
		return model.CreateTripInput{}, err
	}

	endPoint, err := pointFromProto(request.EndPoint, "end_point")
	if err != nil {
		return model.CreateTripInput{}, err
	}

	return model.CreateTripInput{
		UserID:     userID,
		DriverID:   driverID,
		StartPoint: startPoint,
		EndPoint:   endPoint,
		Price:      request.Price,
	}, nil
}

func PositionFromProto(request *tripv1.AddPositionRequest) (domaintrip.Position, error) {
	if request == nil {
		return domaintrip.Position{}, invalidField("request", "is required")
	}

	tripID, err := ParseTripID(request.TripId)
	if err != nil {
		return domaintrip.Position{}, err
	}

	coordinates, err := pointFromProto(request.Coordinates, "coordinates")
	if err != nil {
		return domaintrip.Position{}, err
	}

	recordedAt, err := timeFromProto(request.RecordedAt, "recorded_at")
	if err != nil {
		return domaintrip.Position{}, err
	}

	return domaintrip.Position{
		TripID:      tripID,
		Coordinates: coordinates,
		RecordedAt:  recordedAt,
	}, nil
}

func ParseTripID(value string) (uuid.UUID, error) {
	return uuidFromProto(value, "trip_id")
}

func uuidFromProto(value, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, invalidField(field, "must be a valid UUID")
	}

	return id, nil
}

func pointFromProto(value *tripv1.Coordinates, field string) (domaintrip.Point, error) {
	if value == nil {
		return domaintrip.Point{}, invalidField(field, "is required")
	}

	return domaintrip.Point{
		Latitude:  value.Latitude,
		Longitude: value.Longitude,
	}, nil
}

func timeFromProto(value *timestamppb.Timestamp, field string) (time.Time, error) {
	if value == nil {
		return time.Time{}, invalidField(field, "is required")
	}

	if err := value.CheckValid(); err != nil {
		return time.Time{}, invalidField(field, "must be a valid timestamp")
	}

	return value.AsTime(), nil
}

func invalidField(field, reason string) error {
	return &domaintrip.ValidationError{
		Field:  field,
		Reason: reason,
	}
}
