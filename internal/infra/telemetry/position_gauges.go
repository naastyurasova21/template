package telemetry

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
)

type PositionQueueStats interface {
	Size() int
}

type PositionWorkerStats interface {
	Active() int64
}

func RegisterPositionGauges(
	queue PositionQueueStats,
	workers PositionWorkerStats,
) error {
	meter := otel.Meter("trip-service")

	queueSize, err := meter.Int64ObservableGauge(
		"tripgo.position_requests.queue.size",
		metric.WithDescription("Number of waiting position requests"),
	)
	if err != nil {
		return err
	}

	workersActive, err := meter.Int64ObservableGauge(
		"tripgo.position_requests.workers.active",
		metric.WithDescription("Number of active position workers"),
	)
	if err != nil {
		return err
	}

	_, err = meter.RegisterCallback(
		func(_ context.Context, observer metric.Observer) error {
			observer.ObserveInt64(queueSize, int64(queue.Size()))
			observer.ObserveInt64(workersActive, workers.Active())
			return nil
		},
		queueSize,
		workersActive,
	)

	return err
}
