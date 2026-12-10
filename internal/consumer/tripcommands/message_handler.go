package tripcommands

import (
	"context"
	"fmt"

	kafkago "github.com/segmentio/kafka-go"

	"github.com/naastyurasova21/template/internal/model/events"
)

const (
	reasonInvalidCommand  = "invalid_command"
	reasonProcessingError = "processing_error"

	metricResultOK        = "ok"
	metricResultDuplicate = "duplicate"
	metricResultDLQ       = "dlq"

	logTopic     = "topic"
	logPartition = "partition"
	logOffset    = "offset"
	logError     = "error"
	logReason    = "reason"
)

type MessageHandler struct {
	handler CommandHandler
	dlq     DeadLetterPublisher
	logger  MessageLogger
	metrics CommandMetrics
}

func NewMessageHandler(
	handler CommandHandler,
	dlq DeadLetterPublisher,
	logger MessageLogger,
	metrics CommandMetrics,
) *MessageHandler {
	return &MessageHandler{
		handler: handler,
		dlq:     dlq,
		logger:  logger,
		metrics: metrics,
	}
}

func (h *MessageHandler) HandleMessage(
	ctx context.Context,
	message kafkago.Message,
) error {
	command, err := events.ParseCreateTripCommand(message.Value)
	if err != nil {
		return h.sendToDLQ(ctx, message, reasonInvalidCommand, err)
	}

	result, err := h.handler.Handle(ctx, command)
	if err != nil {
		return h.sendToDLQ(ctx, message, reasonProcessingError, err)
	}

	metricResult := metricResultOK
	if result == ResultDuplicate {
		metricResult = metricResultDuplicate
	}

	h.metrics.IncCommandsConsumed(ctx, metricResult)

	h.logger.InfoContext(
		ctx,
		"trip command processed",
		"command_id", command.CommandID.String(),
		"result", string(result),
		logTopic, message.Topic,
		logPartition, message.Partition,
		logOffset, message.Offset,
	)

	return nil
}

func (h *MessageHandler) sendToDLQ(
	ctx context.Context,
	message kafkago.Message,
	reason string,
	cause error,
) error {
	if err := h.dlq.Publish(ctx, message, reason, cause); err != nil {
		h.logger.ErrorContext(
			ctx,
			"failed to publish command to dlq",
			logTopic, message.Topic,
			logPartition, message.Partition,
			logOffset, message.Offset,
			logReason, reason,
			logError, err,
		)

		return fmt.Errorf("send command to dlq: %w", err)
	}

	h.metrics.IncCommandsConsumed(ctx, metricResultDLQ)

	h.logger.ErrorContext(
		ctx,
		"command sent to dlq",
		logTopic, message.Topic,
		logPartition, message.Partition,
		logOffset, message.Offset,
		logReason, reason,
		logError, cause,
	)

	return nil
}
