package convert

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	tripv1 "github.com/naastyurasova21/template/internal/generated/trip/v1"
	"github.com/naastyurasova21/template/internal/model"
)

func ToProtoTrip(t *model.Trip) *tripv1.Trip {
	if t == nil {
		return nil
	}

	return &tripv1.Trip{
		Id:       t.ID.String(),
		UserId:   t.UserID.String(),
		DriverId: t.DriverID.String(),
		StartPoint: &tripv1.Coordinates{
			Latitude:  t.StartLatitude,
			Longitude: t.StartLongitude,
		},
		EndPoint: &tripv1.Coordinates{
			Latitude:  t.EndLatitude,
			Longitude: t.EndLongitude,
		},
		Price:          t.Price,
		Status:         toProtoStatus(t.Status),
		StartedAt:      toTimestamp(t.StartedAt),
		FinishedAt:     toOptionalTimestamp(t.FinishedAt),
		LastPositionAt: toOptionalTimestamp(t.LastPositionAt),
	}
}

func toProtoStatus(status string) tripv1.TripStatus {
	switch status {
	case "active":
		return tripv1.TripStatus_TRIP_STATUS_ACTIVE
	case "completed":
		return tripv1.TripStatus_TRIP_STATUS_COMPLETED
	default:
		return tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED
	}
}

func toTimestamp(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}

	return timestamppb.New(t)
}

func toOptionalTimestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}

	return toTimestamp(*t)
}
