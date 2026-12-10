package telemetry

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type PushRequester interface {
	RequestPosition(ctx context.Context, driverID, tripID uuid.UUID) error
}

type MeasuredPushClient struct {
	client  PushRequester
	metrics *Metrics
}

func NewMeasuredPushClient(
	client PushRequester,
	metrics *Metrics,
) *MeasuredPushClient {
	return &MeasuredPushClient{
		client:  client,
		metrics: metrics,
	}
}

func (c *MeasuredPushClient) RequestPosition(
	ctx context.Context,
	driverID, tripID uuid.UUID,
) error {
	started := time.Now()

	err := c.client.RequestPosition(ctx, driverID, tripID)

	result := "success"
	if err != nil {
		result = resultError
	}

	c.metrics.ObservePositionRequestDuration(
		ctx,
		time.Since(started),
		result,
	)
	c.metrics.IncPositionRequest(ctx, result)

	return err
}
