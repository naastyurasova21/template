//go:generate go tool mockgen -source=event_publisher.go -destination=event_publisher_mocks_test.go -package=telemetry

package telemetry

import (
	"context"
	"time"

	"github.com/naastyurasova21/template/internal/model/events"
)

type EventPublisher interface {
	PublishTripCompleted(
		ctx context.Context,
		event events.TripCompletedEvent,
	) error
}

type MeasuredEventPublisher struct {
	publisher EventPublisher
	metrics   *Metrics
	topic     string
}

func NewMeasuredEventPublisher(
	publisher EventPublisher,
	metrics *Metrics,
	topic string,
) *MeasuredEventPublisher {
	return &MeasuredEventPublisher{
		publisher: publisher,
		metrics:   metrics,
		topic:     topic,
	}
}

func (p *MeasuredEventPublisher) PublishTripCompleted(
	ctx context.Context,
	event events.TripCompletedEvent,
) error {
	started := time.Now()

	err := p.publisher.PublishTripCompleted(ctx, event)

	result := "ok"
	if err != nil {
		result = resultError
	}

	p.metrics.ObserveMessagingPublishDuration(
		ctx,
		time.Since(started),
		p.topic,
	)

	p.metrics.IncEventsPublished(
		ctx,
		event.EventType,
		result,
	)

	return err
}
