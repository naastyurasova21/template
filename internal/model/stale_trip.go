package model

import (
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"
)

type StaleTrip struct {
	TripID          uuid.UUID
	DriverID        uuid.UUID
	LastActivity    time.Time
	ScanSpanContext trace.SpanContext
}
