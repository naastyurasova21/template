package events

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/domain/trip"
)

type CommandPoint struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

type CreateTripCommand struct {
	CommandID  uuid.UUID     `json:"command_id"`
	UserID     uuid.UUID     `json:"user_id"`
	DriverID   uuid.UUID     `json:"driver_id"`
	StartPoint *CommandPoint `json:"start_point"`
	EndPoint   *CommandPoint `json:"end_point"`
	Price      *int64        `json:"price"`
	IssuedAt   time.Time     `json:"issued_at"`
}

func ParseCreateTripCommand(data []byte) (CreateTripCommand, error) {
	var command CreateTripCommand

	if err := json.Unmarshal(data, &command); err != nil {
		return CreateTripCommand{}, fmt.Errorf("decode create trip command: %w", err)
	}

	if err := command.Validate(); err != nil {
		return CreateTripCommand{}, err
	}

	return command, nil
}

func (c CreateTripCommand) Validate() error {
	if c.CommandID == uuid.Nil {
		return fmt.Errorf("command_id is required")
	}

	if c.IssuedAt.IsZero() {
		return fmt.Errorf("issued_at is required")
	}

	if c.Price == nil {
		return fmt.Errorf("price is required")
	}

	if err := validateCommandPoint(c.StartPoint, "start_point"); err != nil {
		return err
	}

	if err := validateCommandPoint(c.EndPoint, "end_point"); err != nil {
		return err
	}

	domainTrip := trip.Trip{
		UserID:         c.UserID,
		DriverID:       c.DriverID,
		StartLatitude:  *c.StartPoint.Latitude,
		StartLongitude: *c.StartPoint.Longitude,
		EndLatitude:    *c.EndPoint.Latitude,
		EndLongitude:   *c.EndPoint.Longitude,
		Price:          *c.Price,
	}

	return domainTrip.Validate()
}

func validateCommandPoint(point *CommandPoint, field string) error {
	if point == nil {
		return fmt.Errorf("%s is required", field)
	}

	if point.Latitude == nil {
		return fmt.Errorf("%s.latitude is required", field)
	}

	if point.Longitude == nil {
		return fmt.Errorf("%s.longitude is required", field)
	}

	return nil
}
