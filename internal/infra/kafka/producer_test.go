package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"

	"github.com/naastyurasova21/template/internal/model/events"
)

const (
	testTopic  = "trip.events.v1"
	testBroker = "localhost:24092"
)

func testEvent() events.TripCompletedEvent {
	now := time.Now().UTC()

	return events.TripCompletedEvent{
		EventID:    uuid.New(),
		EventType:  events.TripCompletedEventType,
		TripID:     uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		Price:      1450,
		StartedAt:  now.Add(-time.Hour),
		FinishedAt: now,
		OccurredAt: now,
	}
}

func TestPublishTripCompleted(t *testing.T) {
	ctrl := gomock.NewController(t)
	writer := NewMockmessageWriter(ctrl)

	producer := &Producer{
		writer: writer,
		topic:  testTopic,
	}

	event := testEvent()

	writer.EXPECT().
		WriteMessages(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, msgs ...kafkago.Message) error {
			if len(msgs) != 1 {
				t.Fatal("expected one message")
			}

			message := msgs[0]

			if string(message.Key) != event.TripID.String() {
				t.Error("unexpected message key")
			}

			headers := make(map[string]string)
			for _, header := range message.Headers {
				headers[header.Key] = string(header.Value)
			}

			if headers["event_type"] != event.EventType {
				t.Error("unexpected event_type header")
			}

			if headers["event_id"] != event.EventID.String() {
				t.Error("unexpected event_id header")
			}

			if headers["content-type"] != "application/json" {
				t.Error("unexpected content-type header")
			}

			var decoded events.TripCompletedEvent

			if err := json.Unmarshal(message.Value, &decoded); err != nil {
				t.Fatal(err)
			}

			if decoded != event {
				t.Error("unexpected event payload")
			}

			if !message.Time.Equal(event.OccurredAt) {
				t.Error("unexpected message timestamp")
			}

			return nil
		})

	if err := producer.PublishTripCompleted(context.Background(), event); err != nil {
		t.Fatal(err)
	}
}

func TestPublishTripCompletedWriterError(t *testing.T) {
	ctrl := gomock.NewController(t)
	writer := NewMockmessageWriter(ctrl)

	producer := &Producer{
		writer: writer,
		topic:  testTopic,
	}

	expectedErr := errors.New("broker unavailable")

	writer.EXPECT().
		WriteMessages(gomock.Any(), gomock.Any()).
		Return(expectedErr)

	err := producer.PublishTripCompleted(context.Background(), testEvent())

	if !errors.Is(err, expectedErr) {
		t.Errorf("expected %v, got %v", expectedErr, err)
	}
}

func TestPublishTripCompletedMarshalError(t *testing.T) {
	ctrl := gomock.NewController(t)
	writer := NewMockmessageWriter(ctrl)

	producer := &Producer{
		writer: writer,
		topic:  testTopic,
	}

	event := testEvent()
	event.OccurredAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)

	err := producer.PublishTripCompleted(context.Background(), event)
	if err == nil {
		t.Error("expected marshal error")
	}
}

func TestNewProducer(t *testing.T) {
	producer, err := NewProducer(
		[]string{testBroker},
		testTopic,
	)
	if err != nil {
		t.Fatal(err)
	}

	if producer.topic != testTopic {
		t.Error("unexpected topic")
	}

	if err := producer.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNewProducerInvalidConfig(t *testing.T) {
	tests := []struct {
		name    string
		brokers []string
		topic   string
	}{
		{
			name:  "missing brokers",
			topic: testTopic,
		},
		{
			name:    "missing topic",
			brokers: []string{testBroker},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewProducer(tt.brokers, tt.topic)
			if err == nil {
				t.Error("expected configuration error")
			}
		})
	}
}

func TestProducerCloseError(t *testing.T) {
	ctrl := gomock.NewController(t)
	writer := NewMockmessageWriter(ctrl)

	producer := &Producer{
		writer: writer,
		topic:  testTopic,
	}

	expectedErr := errors.New("close failed")

	writer.EXPECT().Close().Return(expectedErr)

	if err := producer.Close(); !errors.Is(err, expectedErr) {
		t.Errorf("expected %v, got %v", expectedErr, err)
	}
}

func TestPublishTripCompletedTracePropagation(t *testing.T) {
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

	ctrl := gomock.NewController(t)
	writer := NewMockmessageWriter(ctrl)

	producer := &Producer{
		writer: writer,
		topic:  testTopic,
	}

	writer.EXPECT().
		WriteMessages(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, msgs ...kafkago.Message) error {
			if len(msgs) != 1 {
				t.Fatal("expected one message")
			}

			carrier := propagation.MapCarrier{}

			for _, header := range msgs[0].Headers {
				carrier.Set(header.Key, string(header.Value))
			}

			extracted := propagation.TraceContext{}.Extract(
				context.Background(),
				carrier,
			)

			extractedSpan := trace.SpanContextFromContext(extracted)
			currentSpan := trace.SpanContextFromContext(ctx)

			if !extractedSpan.IsValid() {
				t.Fatal("expected valid trace context")
			}

			if extractedSpan.TraceID() != span.SpanContext().TraceID() {
				t.Error("unexpected trace ID")
			}

			if extractedSpan.SpanID() != currentSpan.SpanID() {
				t.Error("unexpected span ID")
			}

			if currentSpan.SpanID() == span.SpanContext().SpanID() {
				t.Error("expected child producer span")
			}

			return nil
		})

	if err := producer.PublishTripCompleted(ctx, testEvent()); err != nil {
		t.Fatal(err)
	}
}
