package kafka

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type DLQPublisher struct {
	writer messageWriter
	topic  string
}

func NewDLQPublisher(brokers []string, topic string) (*DLQPublisher, error) {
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

	return &DLQPublisher{
		writer: writer,
		topic:  topic,
	}, nil
}

func (p *DLQPublisher) Publish(
	ctx context.Context,
	original kafkago.Message,
	reason string,
	cause error,
) error {
	ctx, span := otel.Tracer("trip-service").Start(
		ctx,
		"kafka.publish.dlq",
		trace.WithSpanKind(trace.SpanKindProducer),
	)
	defer span.End()

	span.SetAttributes(
		attribute.String("messaging.system", "kafka"),
		attribute.String("messaging.destination.name", p.topic),
		attribute.String("messaging.operation", "publish"),
		attribute.String("dlq.reason", reason),
		attribute.String("dlq.original_topic", original.Topic),
		attribute.Int("dlq.original_partition", original.Partition),
		attribute.Int64("dlq.original_offset", original.Offset),
	)

	occurredAt := time.Now().UTC()

	headers := make([]kafkago.Header, 0, len(original.Headers)+6)

	for _, header := range original.Headers {
		if !strings.HasPrefix(header.Key, "dlq.") {
			headers = append(headers, header)
		}
	}

	errorMessage := ""
	if cause != nil {
		errorMessage = cause.Error()
	}

	headers = append(headers,
		kafkago.Header{
			Key:   "dlq.reason",
			Value: []byte(reason),
		},
		kafkago.Header{
			Key:   "dlq.error",
			Value: []byte(errorMessage),
		},
		kafkago.Header{
			Key:   "dlq.original_topic",
			Value: []byte(original.Topic),
		},
		kafkago.Header{
			Key:   "dlq.original_partition",
			Value: []byte(strconv.Itoa(original.Partition)),
		},
		kafkago.Header{
			Key:   "dlq.original_offset",
			Value: []byte(strconv.FormatInt(original.Offset, 10)),
		},
		kafkago.Header{
			Key:   "dlq.occurred_at",
			Value: []byte(occurredAt.Format(time.RFC3339Nano)),
		},
	)

	message := kafkago.Message{
		Key:     original.Key,
		Value:   original.Value,
		Headers: headers,
		Time:    original.Time,
	}

	if err := p.writer.WriteMessages(ctx, message); err != nil {
		err = fmt.Errorf("publish message to dlq: %w", err)
		span.RecordError(err)
		span.SetStatus(otelcodes.Error, err.Error())

		return err
	}

	return nil
}

func (p *DLQPublisher) Close() error {
	return p.writer.Close()
}
