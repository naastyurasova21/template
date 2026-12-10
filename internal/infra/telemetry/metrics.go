package telemetry

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type Metrics struct {
	TripsCreated             metric.Int64Counter
	TripsCompleted           metric.Int64Counter
	StaleChecks              metric.Int64Counter
	PositionsSaved           metric.Int64Counter
	PositionRequests         metric.Int64Counter
	PositionRequestsDuration metric.Float64Histogram
	MessagingPublishDuration metric.Float64Histogram
	EventsPublished          metric.Int64Counter
	CommandsConsumed         metric.Int64Counter
	ConsumerLag              metric.Int64Gauge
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
	positionRequests, err := meter.Int64Counter(
		"tripgo.position_requests",
		metric.WithDescription("Number of position request processing results"),
	)
	if err != nil {
		return nil, err
	}

	positionRequestsDuration, err := meter.Float64Histogram(
		"tripgo.position_requests.duration",
		metric.WithDescription("Position request processing duration"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, err
	}
	messagingPublishDuration, err := meter.Float64Histogram(
		"messaging.publish.duration",
		metric.WithDescription("Kafka message publishing duration"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, err
	}

	eventsPublished, err := meter.Int64Counter(
		"tripgo.events.published",
		metric.WithDescription("Number of event publication results"),
	)
	if err != nil {
		return nil, err
	}
	commandsConsumed, err := meter.Int64Counter(
		"tripgo.commands.consumed",
		metric.WithDescription("Number of consumed command processing results"),
	)
	if err != nil {
		return nil, err
	}

	consumerLag, err := meter.Int64Gauge(
		"tripgo.consumer.lag",
		metric.WithDescription("Total consumer lag across assigned partitions"),
	)
	if err != nil {
		return nil, err
	}

	return &Metrics{
		TripsCreated:             created,
		TripsCompleted:           completed,
		StaleChecks:              staleChecks,
		PositionsSaved:           positionsSaved,
		PositionRequests:         positionRequests,
		PositionRequestsDuration: positionRequestsDuration,
		MessagingPublishDuration: messagingPublishDuration,
		EventsPublished:          eventsPublished,
		CommandsConsumed:         commandsConsumed,
		ConsumerLag:              consumerLag,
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

func (m *Metrics) IncPositionRequest(ctx context.Context, result string) {
	m.PositionRequests.Add(
		ctx,
		1,
		metric.WithAttributes(attribute.String("result", result)),
	)
}

func (m *Metrics) ObservePositionRequestDuration(
	ctx context.Context,
	duration time.Duration,
	result string,
) {
	m.PositionRequestsDuration.Record(
		ctx,
		duration.Seconds(),
		metric.WithAttributes(attribute.String("result", result)),
	)
}

func (m *Metrics) ObserveMessagingPublishDuration(
	ctx context.Context,
	duration time.Duration,
	topic string,
) {
	m.MessagingPublishDuration.Record(
		ctx,
		duration.Seconds(),
		metric.WithAttributes(
			attribute.String("messaging.destination.name", topic),
		),
	)
}

func (m *Metrics) IncEventsPublished(
	ctx context.Context,
	eventType string,
	result string,
) {
	m.EventsPublished.Add(
		ctx,
		1,
		metric.WithAttributes(
			attribute.String("event_type", eventType),
			attribute.String("result", result),
		),
	)
}

func (m *Metrics) IncCommandsConsumed(
	ctx context.Context,
	result string,
) {
	m.CommandsConsumed.Add(
		ctx,
		1,
		metric.WithAttributes(attribute.String("result", result)),
	)
}

func (m *Metrics) RecordConsumerLag(
	ctx context.Context,
	lag int64,
) {
	m.ConsumerLag.Record(ctx, lag)
}
