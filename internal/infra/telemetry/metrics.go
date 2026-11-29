package telemetry

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type Metrics struct {
	TripsCreated   metric.Int64Counter
	TripsCompleted metric.Int64Counter
	StaleChecks    metric.Int64Counter
	PositionsSaved metric.Int64Counter
}

func NewMetrics() (*Metrics, error) {
	meter := otel.Meter("trip-service")

	created, err := meter.Int64Counter(
		"tripgo.trips.created",
		metric.WithDescription("Number of created trips"),
	)
	if err != nil {
		return nil, err
	}

	completed, err := meter.Int64Counter(
		"tripgo.trips.completed",
		metric.WithDescription("Number of completed trips"),
	)
	if err != nil {
		return nil, err
	}
	staleChecks, err := meter.Int64Counter(
		"tripgo.stale_checks",
		metric.WithDescription("Number of stale trip queue submission attempts"),
	)
	if err != nil {
		return nil, err
	}
	positionsSaved, err := meter.Int64Counter(
		"tripgo.positions.saved",
		metric.WithDescription("Number of successfully saved trip positions"),
	)
	if err != nil {
		return nil, err
	}

	return &Metrics{
		TripsCreated:   created,
		TripsCompleted: completed,
		StaleChecks:    staleChecks,
		PositionsSaved: positionsSaved,
	}, nil
}

func (m *Metrics) IncCreated(ctx context.Context) {
	m.TripsCreated.Add(ctx, 1)
}

func (m *Metrics) IncCompleted(ctx context.Context) {
	m.TripsCompleted.Add(ctx, 1)
}

func (m *Metrics) IncStaleCheck(ctx context.Context, result string) {
	m.StaleChecks.Add(
		ctx,
		1,
		metric.WithAttributes(attribute.String("result", result)),
	)
}

func (m *Metrics) IncPositionSaved(ctx context.Context) {
	m.PositionsSaved.Add(ctx, 1)
}
