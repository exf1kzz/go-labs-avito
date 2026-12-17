package convert

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	tripv1 "github.com/exf1kzz/go-labs-avito/internal/generated/trip/v1"
)

func TripToProto(trip domaintrip.Trip) *tripv1.Trip {
	return &tripv1.Trip{
		Id:             trip.ID.String(),
		UserId:         trip.UserID.String(),
		DriverId:       trip.DriverID.String(),
		StartPoint:     pointToProto(trip.StartPoint),
		EndPoint:       pointToProto(trip.EndPoint),
		Price:          trip.Price,
		Status:         statusToProto(trip.Status),
		StartedAt:      timestamppb.New(trip.StartedAt),
		FinishedAt:     optionalTimeToProto(trip.FinishedAt),
		LastPositionAt: optionalTimeToProto(trip.LastPositionAt),
	}
}

func PositionToProto(position domaintrip.Position) *tripv1.Position {
	return &tripv1.Position{
		Id:          position.ID,
		TripId:      position.TripID.String(),
		Coordinates: pointToProto(position.Coordinates),
		RecordedAt:  timestamppb.New(position.RecordedAt),
	}
}

func pointToProto(point domaintrip.Point) *tripv1.Coordinates {
	return &tripv1.Coordinates{
		Latitude:  point.Latitude,
		Longitude: point.Longitude,
	}
}

func statusToProto(status domaintrip.TripStatus) tripv1.TripStatus {
	switch status {
	case domaintrip.ActiveStatus:
		return tripv1.TripStatus_TRIP_STATUS_ACTIVE
	case domaintrip.CompletedStatus:
		return tripv1.TripStatus_TRIP_STATUS_COMPLETED
	default:
		return tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED
	}
}

func optionalTimeToProto(value *time.Time) *timestamppb.Timestamp {
	if value == nil {
		return nil
	}

	return timestamppb.New(*value)
}
