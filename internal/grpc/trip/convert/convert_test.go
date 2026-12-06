package convert_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/domain/trip"
	tripv1 "github.com/naastyurasova21/template/internal/generated/trip/v1"
	"github.com/naastyurasova21/template/internal/grpc/trip/convert"
	"github.com/naastyurasova21/template/internal/model"
)

func TestToProtoTrip_Nil(t *testing.T) {
	if convert.ToProtoTrip(nil) != nil {
		t.Fatal("expected nil")
	}
}

func TestToProtoTrip_Fields(t *testing.T) {
	now := time.Now().UTC()
	finishedAt := now.Add(time.Hour)

	input := &model.Trip{
		ID:             uuid.New(),
		UserID:         uuid.New(),
		DriverID:       uuid.New(),
		StartLatitude:  55.75,
		StartLongitude: 37.61,
		EndLatitude:    55.80,
		EndLongitude:   37.70,
		Price:          1500,
		Status:         string(trip.StatusCompleted),
		StartedAt:      now,
		FinishedAt:     &finishedAt,
		LastPositionAt: &now,
		CreatedAt:      now,
		UpdatedAt:      finishedAt,
	}

	got := convert.ToProtoTrip(input)

	if got == nil {
		t.Fatal("expected trip")
	}

	if got.GetId() != input.ID.String() ||
		got.GetUserId() != input.UserID.String() ||
		got.GetDriverId() != input.DriverID.String() {
		t.Error("unexpected identifiers")
	}

	if got.GetPrice() != input.Price {
		t.Error("unexpected price")
	}

	if got.GetStatus() != tripv1.TripStatus_TRIP_STATUS_COMPLETED {
		t.Error("unexpected status")
	}

	if got.GetStartPoint().GetLatitude() != input.StartLatitude ||
		got.GetStartPoint().GetLongitude() != input.StartLongitude {
		t.Error("unexpected start point")
	}

	if got.GetEndPoint().GetLatitude() != input.EndLatitude ||
		got.GetEndPoint().GetLongitude() != input.EndLongitude {
		t.Error("unexpected end point")
	}

	if got.GetStartedAt() == nil ||
		!got.GetStartedAt().AsTime().Equal(input.StartedAt) {
		t.Error("unexpected started_at")
	}

	if got.GetFinishedAt() == nil ||
		!got.GetFinishedAt().AsTime().Equal(finishedAt) {
		t.Error("unexpected finished_at")
	}
}

func TestToProtoTrip_Status(t *testing.T) {
	tests := []struct {
		name   string
		status string
		want   tripv1.TripStatus
	}{
		{
			name:   "active",
			status: string(trip.StatusActive),
			want:   tripv1.TripStatus_TRIP_STATUS_ACTIVE,
		},
		{
			name:   "completed",
			status: string(trip.StatusCompleted),
			want:   tripv1.TripStatus_TRIP_STATUS_COMPLETED,
		},
		{
			name:   "unknown",
			status: "unknown",
			want:   tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convert.ToProtoTrip(&model.Trip{
				Status: tt.status,
			})

			if got.GetStatus() != tt.want {
				t.Errorf(
					"status = %v, want %v",
					got.GetStatus(),
					tt.want,
				)
			}
		})
	}
}

func TestToProtoTrip_ZeroTimes(t *testing.T) {
	got := convert.ToProtoTrip(&model.Trip{})

	if got.GetStartedAt() != nil {
		t.Error("expected nil started_at")
	}

	if got.GetFinishedAt() != nil {
		t.Error("expected nil finished_at")
	}
}

func TestToProtoTrip_ZeroTimePointers(t *testing.T) {
	zero := time.Time{}

	got := convert.ToProtoTrip(&model.Trip{
		FinishedAt:     &zero,
		LastPositionAt: &zero,
	})

	if got.GetFinishedAt() != nil {
		t.Error("expected nil finished_at")
	}
}

func TestToProtoPosition_Nil(t *testing.T) {
	if convert.ToProtoPosition(nil) != nil {
		t.Fatal("expected nil")
	}
}

func TestToProtoPosition_Fields(t *testing.T) {
	input := &model.TripPosition{
		ID:         1,
		TripID:     uuid.New(),
		Latitude:   55.75,
		Longitude:  37.61,
		RecordedAt: time.Now().UTC(),
	}

	got := convert.ToProtoPosition(input)

	if got == nil {
		t.Fatal("expected position")
	}

	if got.GetId() != input.ID {
		t.Error("unexpected ID")
	}

	if got.GetTripId() != input.TripID.String() {
		t.Error("unexpected trip ID")
	}

	if got.GetCoordinates().GetLatitude() != input.Latitude ||
		got.GetCoordinates().GetLongitude() != input.Longitude {
		t.Error("unexpected coordinates")
	}

	if got.GetRecordedAt() == nil ||
		!got.GetRecordedAt().AsTime().Equal(input.RecordedAt) {
		t.Error("unexpected recorded_at")
	}
}

func TestToProtoPosition_ZeroTime(t *testing.T) {
	got := convert.ToProtoPosition(&model.TripPosition{})

	if got.GetRecordedAt() != nil {
		t.Error("expected nil recorded_at")
	}
}
