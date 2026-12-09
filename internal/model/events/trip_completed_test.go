package events_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
	"github.com/naastyurasova21/template/internal/model/events"
)

const completedStatus = "completed"

func TestNewTripCompletedEvent(t *testing.T) {
	startedAt := time.Now().Add(-time.Hour)
	finishedAt := time.Now()

	trip := model.Trip{
		ID:         uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		Price:      1450,
		Status:     completedStatus,
		StartedAt:  startedAt,
		FinishedAt: &finishedAt,
	}

	before := time.Now().UTC()

	event, err := events.NewTripCompletedEvent(trip)
	if err != nil {
		t.Fatal(err)
	}

	after := time.Now().UTC()

	if event.EventID == uuid.Nil {
		t.Error("expected non-empty event ID")
	}

	if event.EventType != "trip.completed" {
		t.Errorf("unexpected event type: %s", event.EventType)
	}

	if event.TripID != trip.ID ||
		event.UserID != trip.UserID ||
		event.DriverID != trip.DriverID ||
		event.Price != trip.Price {
		t.Error("unexpected trip data")
	}

	if event.StartedAt != startedAt.UTC() {
		t.Error("unexpected started_at")
	}

	if event.FinishedAt != finishedAt.UTC() {
		t.Error("unexpected finished_at")
	}

	if event.OccurredAt.Before(before) || event.OccurredAt.After(after) {
		t.Error("unexpected occurred_at")
	}

	if event.OccurredAt.Location() != time.UTC {
		t.Error("expected UTC occurred_at")
	}

	second, err := events.NewTripCompletedEvent(trip)
	if err != nil {
		t.Fatal(err)
	}

	if second.EventID == event.EventID {
		t.Error("expected unique event IDs")
	}
}

func TestNewTripCompletedEventInvalidTrip(t *testing.T) {
	finishedAt := time.Now()

	tests := []struct {
		name string
		trip model.Trip
	}{
		{
			name: "missing finished_at",
			trip: model.Trip{
				Status: completedStatus,
			},
		},
		{
			name: "active trip",
			trip: model.Trip{
				Status:     "active",
				FinishedAt: &finishedAt,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := events.NewTripCompletedEvent(tt.trip)
			if err == nil {
				t.Error("expected error")
			}
		})
	}
}

func TestTripCompletedEventJSON(t *testing.T) {
	finishedAt := time.Now().UTC()

	event, err := events.NewTripCompletedEvent(model.Trip{
		ID:         uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		Price:      1450,
		Status:     completedStatus,
		StartedAt:  finishedAt.Add(-time.Hour),
		FinishedAt: &finishedAt,
	})
	if err != nil {
		t.Fatal(err)
	}

	data, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}

	var fields map[string]json.RawMessage

	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}

	expected := []string{
		"event_id",
		"event_type",
		"trip_id",
		"user_id",
		"driver_id",
		"price",
		"started_at",
		"finished_at",
		"occurred_at",
	}

	if len(fields) != len(expected) {
		t.Errorf("unexpected number of fields: %d", len(fields))
	}

	for _, field := range expected {
		if _, ok := fields[field]; !ok {
			t.Errorf("missing field: %s", field)
		}
	}

	if string(fields["price"]) != "1450" {
		t.Error("price must be a JSON integer")
	}
}
