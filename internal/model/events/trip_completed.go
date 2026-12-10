package events

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

const TripCompletedEventType = "trip.completed"

type TripCompletedEvent struct {
	EventID    uuid.UUID `json:"event_id"`
	EventType  string    `json:"event_type"`
	TripID     uuid.UUID `json:"trip_id"`
	UserID     uuid.UUID `json:"user_id"`
	DriverID   uuid.UUID `json:"driver_id"`
	Price      int64     `json:"price"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	OccurredAt time.Time `json:"occurred_at"`
}

func NewTripCompletedEvent(
	trip model.Trip,
) (TripCompletedEvent, error) {
	if trip.FinishedAt == nil {
		return TripCompletedEvent{}, fmt.Errorf("trip finished_at is required")
	}

	if trip.Status != "completed" {
		return TripCompletedEvent{}, fmt.Errorf("trip must be completed")
	}

	return TripCompletedEvent{
		EventID:    uuid.New(),
		EventType:  TripCompletedEventType,
		TripID:     trip.ID,
		UserID:     trip.UserID,
		DriverID:   trip.DriverID,
		Price:      trip.Price,
		StartedAt:  trip.StartedAt.UTC(),
		FinishedAt: trip.FinishedAt.UTC(),
		OccurredAt: time.Now().UTC(),
	}, nil
}
