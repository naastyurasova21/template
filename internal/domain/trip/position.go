package trip

import (
	"time"

	"github.com/google/uuid"
)

type Position struct {
	TripID     uuid.UUID
	Latitude   float64
	Longitude  float64
	RecordedAt time.Time
	CreatedAt  time.Time
}

func NewPosition(
	tripID uuid.UUID,
	latitude, longitude float64,
	recordedAt, now time.Time,
) (*Position, error) {
	p := &Position{
		TripID:     tripID,
		Latitude:   latitude,
		Longitude:  longitude,
		RecordedAt: recordedAt,
		CreatedAt:  now,
	}

	if err := p.Validate(now); err != nil {
		return nil, err
	}

	return p, nil
}

func (p *Position) Validate(now time.Time) error {
	if p.TripID == uuid.Nil {
		return newValidationError("trip_id", "must not be empty")
	}

	if err := validateCoordinates(p.Latitude, p.Longitude, "coordinates"); err != nil {
		return err
	}

	if p.RecordedAt.IsZero() {
		return newValidationError("recorded_at", "must not be empty")
	}

	if p.RecordedAt.After(now.Add(time.Minute)) {
		return newValidationError("recorded_at", "must not be more than 1 minute in the future")
	}

	return nil
}
