package kafka

import (
	"context"
	"errors"
	"testing"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"
)

const testCommandsTopic = "trip.commands.v1"

func newConsumerMessage(offset int64) kafkago.Message {
	return kafkago.Message{
		Topic:     testCommandsTopic,
		Partition: 1,
		Offset:    offset,
		Key:       []byte("driver-id"),
		Value:     []byte(`{"command_id":"test"}`),
	}
}

func expectedOffsets(message kafkago.Message) map[string]map[int]int64 {
	return map[string]map[int]int64{
		message.Topic: {
			message.Partition: message.Offset + 1,
		},
	}
}

func TestConsumer_ProcessMessage_Success(t *testing.T) {
	ctrl := gomock.NewController(t)

	handler := NewMockMessageHandler(ctrl)
	committer := NewMockoffsetCommitter(ctrl)

	consumer := NewConsumer(nil, testCommandsTopic, "trip-service", handler)

	message := newConsumerMessage(10)

	gomock.InOrder(
		handler.EXPECT().
			HandleMessage(gomock.Any(), message).
			Return(nil),
		committer.EXPECT().
			CommitOffsets(expectedOffsets(message)).
			Return(nil),
	)

	err := consumer.processMessage(context.Background(), committer, message)
	if err != nil {
		t.Fatal(err)
	}
}

func TestConsumer_ProcessMessage_HandlerError(t *testing.T) {
	ctrl := gomock.NewController(t)

	handler := NewMockMessageHandler(ctrl)
	committer := NewMockoffsetCommitter(ctrl)

	consumer := NewConsumer(nil, testCommandsTopic, "trip-service", handler)

	message := newConsumerMessage(10)
	expectedErr := errors.New("handler failed")

	handler.EXPECT().
		HandleMessage(gomock.Any(), message).
		Return(expectedErr)

	err := consumer.processMessage(context.Background(), committer, message)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestConsumer_ProcessMessage_CommitError(t *testing.T) {
	ctrl := gomock.NewController(t)

	handler := NewMockMessageHandler(ctrl)
	committer := NewMockoffsetCommitter(ctrl)

	consumer := NewConsumer(nil, testCommandsTopic, "trip-service", handler)

	message := newConsumerMessage(10)
	expectedErr := errors.New("commit failed")

	gomock.InOrder(
		handler.EXPECT().
			HandleMessage(gomock.Any(), message).
			Return(nil),
		committer.EXPECT().
			CommitOffsets(expectedOffsets(message)).
			Return(expectedErr),
	)

	err := consumer.processMessage(context.Background(), committer, message)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestConsumer_RunPartition_Sequential(t *testing.T) {
	ctrl := gomock.NewController(t)

	handler := NewMockMessageHandler(ctrl)
	reader := NewMockmessageReader(ctrl)
	committer := NewMockoffsetCommitter(ctrl)

	consumer := NewConsumer(nil, testCommandsTopic, "trip-service", handler)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	first := newConsumerMessage(10)
	second := newConsumerMessage(11)

	gomock.InOrder(
		reader.EXPECT().
			SetOffset(int64(10)).
			Return(nil),
		reader.EXPECT().
			FetchMessage(gomock.Any()).
			Return(first, nil),
		handler.EXPECT().
			HandleMessage(gomock.Any(), first).
			Return(nil),
		committer.EXPECT().
			CommitOffsets(expectedOffsets(first)).
			Return(nil),
		reader.EXPECT().
			FetchMessage(gomock.Any()).
			Return(second, nil),
		handler.EXPECT().
			HandleMessage(gomock.Any(), second).
			Return(nil),
		committer.EXPECT().
			CommitOffsets(expectedOffsets(second)).
			DoAndReturn(func(_ map[string]map[int]int64) error {
				cancel()
				return nil
			}),
		reader.EXPECT().
			Close().
			Return(nil),
	)

	err := consumer.runPartition(ctx, reader, committer, 10)
	if err != nil {
		t.Fatal(err)
	}
}

func TestConsumer_RunPartition_SetOffsetError(t *testing.T) {
	ctrl := gomock.NewController(t)

	reader := NewMockmessageReader(ctrl)

	consumer := NewConsumer(
		nil,
		testCommandsTopic,
		"trip-service",
		NewMockMessageHandler(ctrl),
	)

	expectedErr := errors.New("set offset failed")

	gomock.InOrder(
		reader.EXPECT().
			SetOffset(int64(10)).
			Return(expectedErr),
		reader.EXPECT().
			Close().
			Return(nil),
	)

	err := consumer.runPartition(
		context.Background(),
		reader,
		NewMockoffsetCommitter(ctrl),
		10,
	)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestConsumer_RunPartition_FetchError(t *testing.T) {
	ctrl := gomock.NewController(t)

	reader := NewMockmessageReader(ctrl)

	consumer := NewConsumer(
		nil,
		testCommandsTopic,
		"trip-service",
		NewMockMessageHandler(ctrl),
	)

	expectedErr := errors.New("fetch failed")

	gomock.InOrder(
		reader.EXPECT().
			SetOffset(int64(10)).
			Return(nil),
		reader.EXPECT().
			FetchMessage(gomock.Any()).
			Return(kafkago.Message{}, expectedErr),
		reader.EXPECT().
			Close().
			Return(nil),
	)

	err := consumer.runPartition(
		context.Background(),
		reader,
		NewMockoffsetCommitter(ctrl),
		10,
	)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestConsumer_RunPartition_HandlerError(t *testing.T) {
	ctrl := gomock.NewController(t)

	handler := NewMockMessageHandler(ctrl)
	reader := NewMockmessageReader(ctrl)
	committer := NewMockoffsetCommitter(ctrl)

	consumer := NewConsumer(nil, testCommandsTopic, "trip-service", handler)

	message := newConsumerMessage(10)
	expectedErr := errors.New("processing failed")

	gomock.InOrder(
		reader.EXPECT().
			SetOffset(int64(10)).
			Return(nil),
		reader.EXPECT().
			FetchMessage(gomock.Any()).
			Return(message, nil),
		handler.EXPECT().
			HandleMessage(gomock.Any(), message).
			Return(expectedErr),
		reader.EXPECT().
			Close().
			Return(nil),
	)

	err := consumer.runPartition(
		context.Background(),
		reader,
		committer,
		10,
	)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if len(consumer.sem) != 0 {
		t.Error("semaphore slot was not released")
	}
}

func TestConsumer_RunPartition_GracefulShutdown(t *testing.T) {
	ctrl := gomock.NewController(t)

	handler := NewMockMessageHandler(ctrl)
	reader := NewMockmessageReader(ctrl)
	committer := NewMockoffsetCommitter(ctrl)

	consumer := NewConsumer(nil, testCommandsTopic, "trip-service", handler)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	message := newConsumerMessage(10)

	gomock.InOrder(
		reader.EXPECT().
			SetOffset(int64(10)).
			Return(nil),
		reader.EXPECT().
			FetchMessage(gomock.Any()).
			Return(message, nil),
		handler.EXPECT().
			HandleMessage(gomock.Any(), message).
			DoAndReturn(func(processCtx context.Context, _ kafkago.Message) error {
				cancel()

				if processCtx.Err() != nil {
					t.Error("active processing was cancelled")
				}

				if _, ok := processCtx.Deadline(); !ok {
					t.Error("processing timeout is missing")
				}

				return nil
			}),
		committer.EXPECT().
			CommitOffsets(expectedOffsets(message)).
			Return(nil),
		reader.EXPECT().
			Close().
			Return(nil),
	)

	err := consumer.runPartition(ctx, reader, committer, 10)
	if err != nil {
		t.Fatal(err)
	}
}

func TestConsumer_RunPartition_ParallelismLimit(t *testing.T) {
	ctrl := gomock.NewController(t)

	handler := NewMockMessageHandler(ctrl)
	reader := NewMockmessageReader(ctrl)
	committer := NewMockoffsetCommitter(ctrl)

	consumer := NewConsumer(nil, testCommandsTopic, "trip-service", handler)

	for i := 0; i < cap(consumer.sem); i++ {
		consumer.sem <- struct{}{}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fetched := make(chan struct{})
	done := make(chan error, 1)

	gomock.InOrder(
		reader.EXPECT().
			SetOffset(int64(10)).
			Return(nil),
		reader.EXPECT().
			FetchMessage(gomock.Any()).
			DoAndReturn(func(_ context.Context) (kafkago.Message, error) {
				close(fetched)
				return newConsumerMessage(10), nil
			}),
		reader.EXPECT().
			Close().
			Return(nil),
	)

	go func() {
		done <- consumer.runPartition(ctx, reader, committer, 10)
	}()

	select {
	case <-fetched:
	case <-time.After(3 * time.Second):
		t.Fatal("message was not fetched")
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("partition did not stop")
	}

	if len(consumer.sem) != defaultConsumerParallelism {
		t.Error("semaphore capacity was unexpectedly changed")
	}
}

func TestConsumer_TracePropagation(t *testing.T) {
	provider := sdktrace.NewTracerProvider()

	previousProvider := otel.GetTracerProvider()
	previousPropagator := otel.GetTextMapPropagator()

	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
		_ = provider.Shutdown(context.Background())
	})

	ctx, span := provider.Tracer("test").Start(
		context.Background(),
		"parent",
	)
	defer span.End()

	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)

	message := newConsumerMessage(10)

	for key, value := range carrier {
		message.Headers = append(message.Headers, kafkago.Header{
			Key:   key,
			Value: []byte(value),
		})
	}

	ctrl := gomock.NewController(t)

	handler := NewMockMessageHandler(ctrl)
	committer := NewMockoffsetCommitter(ctrl)

	consumer := NewConsumer(
		nil,
		testCommandsTopic,
		"trip-service",
		handler,
	)

	gomock.InOrder(
		handler.EXPECT().
			HandleMessage(gomock.Any(), message).
			DoAndReturn(func(ctx context.Context, _ kafkago.Message) error {
				current := trace.SpanContextFromContext(ctx)
				parent := span.SpanContext()

				if !current.IsValid() {
					t.Fatal("expected valid span context")
				}

				if current.TraceID() != parent.TraceID() {
					t.Error("unexpected trace ID")
				}

				if current.SpanID() == parent.SpanID() {
					t.Error("expected child consumer span")
				}

				return nil
			}),
		committer.EXPECT().
			CommitOffsets(expectedOffsets(message)).
			Return(nil),
	)

	err := consumer.processMessage(
		context.Background(),
		committer,
		message,
	)
	if err != nil {
		t.Fatal(err)
	}
}
