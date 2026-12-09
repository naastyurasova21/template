package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/naastyurasova21/template/internal/model/events"
)

type Producer struct {
	writer messageWriter
	topic  string
}

func NewProducer(brokers []string, topic string) (*Producer, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("kafka brokers are required")
	}

	if strings.TrimSpace(topic) == "" {
		return nil, fmt.Errorf("kafka topic is required")
	}

	writer := &kafkago.Writer{
		Addr:         kafkago.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafkago.Hash{},
		RequiredAcks: kafkago.RequireAll,
		Async:        false,
		WriteTimeout: 5 * time.Second,
		ReadTimeout:  5 * time.Second,
		MaxAttempts:  3,
		BatchTimeout: 10 * time.Millisecond,
	}

	return &Producer{
		writer: writer,
		topic:  topic,
	}, nil
}

func (p *Producer) PublishTripCompleted(
	ctx context.Context,
	event events.TripCompletedEvent,
) error {
	ctx, span := otel.Tracer("trip-service").Start(
		ctx,
		"kafka.publish",
		trace.WithSpanKind(trace.SpanKindProducer),
	)
	defer span.End()

	span.SetAttributes(
		attribute.String("messaging.system", "kafka"),
		attribute.String("messaging.destination.name", p.topic),
		attribute.String("messaging.operation", "publish"),
		attribute.String("event.id", event.EventID.String()),
		attribute.String("event.type", event.EventType),
		attribute.String("trip.id", event.TripID.String()),
	)

	data, err := json.Marshal(event)
	if err != nil {
		err = fmt.Errorf("marshal trip completed event: %w", err)
		span.RecordError(err)
		span.SetStatus(otelcodes.Error, err.Error())

		return err
	}

	headers := []kafkago.Header{
		{
			Key:   "event_type",
			Value: []byte(event.EventType),
		},
		{
			Key:   "event_id",
			Value: []byte(event.EventID.String()),
		},
		{
			Key:   "content-type",
			Value: []byte("application/json"),
		},
	}

	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)

	for key, value := range carrier {
		headers = append(headers, kafkago.Header{
			Key:   key,
			Value: []byte(value),
		})
	}

	message := kafkago.Message{
		Key:     []byte(event.TripID.String()),
		Value:   data,
		Headers: headers,
		Time:    event.OccurredAt,
	}

	if err := p.writer.WriteMessages(ctx, message); err != nil {
		err = fmt.Errorf("publish trip completed event: %w", err)
		span.RecordError(err)
		span.SetStatus(otelcodes.Error, err.Error())

		return err
	}

	return nil
}

func (p *Producer) Close() error {
	return p.writer.Close()
}
