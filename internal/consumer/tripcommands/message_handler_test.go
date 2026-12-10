package tripcommands_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	kafkago "github.com/segmentio/kafka-go"
	"go.uber.org/mock/gomock"

	"github.com/naastyurasova21/template/internal/consumer/tripcommands"
)

const (
	messageTopic          = "trip.commands.v1"
	invalidCommandReason  = "invalid_command"
	processingErrorReason = "processing_error"
)

func newKafkaMessage(t *testing.T) kafkago.Message {
	t.Helper()

	command := newCommand()

	data, err := json.Marshal(command)
	if err != nil {
		t.Fatal(err)
	}

	return kafkago.Message{
		Topic:     messageTopic,
		Partition: 1,
		Offset:    10,
		Key:       []byte(command.DriverID.String()),
		Value:     data,
	}
}

func TestMessageHandler_Success(t *testing.T) {
	results := []tripcommands.Result{
		tripcommands.ResultCreated,
		tripcommands.ResultDuplicate,
	}

	for _, result := range results {
		t.Run(string(result), func(t *testing.T) {
			ctrl := gomock.NewController(t)

			handler := NewMockCommandHandler(ctrl)
			dlq := NewMockDeadLetterPublisher(ctrl)
			logger := NewMockMessageLogger(ctrl)

			messageHandler := tripcommands.NewMessageHandler(
				handler,
				dlq,
				logger,
			)

			message := newKafkaMessage(t)

			handler.EXPECT().
				Handle(gomock.Any(), gomock.Any()).
				Return(result, nil)

			logger.EXPECT().
				InfoContext(
					gomock.Any(),
					"trip command processed",
					gomock.Any(),
				)

			err := messageHandler.HandleMessage(
				context.Background(),
				message,
			)
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestMessageHandler_InvalidCommand(t *testing.T) {
	ctrl := gomock.NewController(t)

	handler := NewMockCommandHandler(ctrl)
	dlq := NewMockDeadLetterPublisher(ctrl)
	logger := NewMockMessageLogger(ctrl)

	messageHandler := tripcommands.NewMessageHandler(
		handler,
		dlq,
		logger,
	)

	message := kafkago.Message{
		Topic:     messageTopic,
		Partition: 1,
		Offset:    10,
		Value:     []byte("invalid json"),
	}

	gomock.InOrder(
		dlq.EXPECT().
			Publish(
				gomock.Any(),
				message,
				invalidCommandReason,
				gomock.Any(),
			).
			Return(nil),
		logger.EXPECT().
			ErrorContext(
				gomock.Any(),
				"command sent to dlq",
				gomock.Any(),
			),
	)

	err := messageHandler.HandleMessage(
		context.Background(),
		message,
	)
	if err != nil {
		t.Fatal(err)
	}
}

func TestMessageHandler_ProcessingError(t *testing.T) {
	ctrl := gomock.NewController(t)

	handler := NewMockCommandHandler(ctrl)
	dlq := NewMockDeadLetterPublisher(ctrl)
	logger := NewMockMessageLogger(ctrl)

	messageHandler := tripcommands.NewMessageHandler(
		handler,
		dlq,
		logger,
	)

	message := newKafkaMessage(t)
	expectedErr := errors.New("processing failed")

	gomock.InOrder(
		handler.EXPECT().
			Handle(gomock.Any(), gomock.Any()).
			Return(tripcommands.Result(""), expectedErr),
		dlq.EXPECT().
			Publish(
				gomock.Any(),
				message,
				processingErrorReason,
				expectedErr,
			).
			Return(nil),
		logger.EXPECT().
			ErrorContext(
				gomock.Any(),
				"command sent to dlq",
				gomock.Any(),
			),
	)

	err := messageHandler.HandleMessage(
		context.Background(),
		message,
	)
	if err != nil {
		t.Fatal(err)
	}
}

func TestMessageHandler_DLQError(t *testing.T) {
	ctrl := gomock.NewController(t)

	handler := NewMockCommandHandler(ctrl)
	dlq := NewMockDeadLetterPublisher(ctrl)
	logger := NewMockMessageLogger(ctrl)

	messageHandler := tripcommands.NewMessageHandler(
		handler,
		dlq,
		logger,
	)

	message := newKafkaMessage(t)
	processingErr := errors.New("processing failed")
	publishErr := errors.New("dlq unavailable")

	gomock.InOrder(
		handler.EXPECT().
			Handle(gomock.Any(), gomock.Any()).
			Return(tripcommands.Result(""), processingErr),
		dlq.EXPECT().
			Publish(
				gomock.Any(),
				message,
				processingErrorReason,
				processingErr,
			).
			Return(publishErr),
		logger.EXPECT().
			ErrorContext(
				gomock.Any(),
				"failed to publish command to dlq",
				gomock.Any(),
			),
	)

	err := messageHandler.HandleMessage(
		context.Background(),
		message,
	)
	if !errors.Is(err, publishErr) {
		t.Fatalf("expected %v, got %v", publishErr, err)
	}
}
