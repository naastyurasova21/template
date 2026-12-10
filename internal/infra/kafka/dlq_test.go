package kafka

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"go.uber.org/mock/gomock"
)

const (
	testDLQTopic  = "trip.commands.v1.dlq"
	testDLQReason = "invalid_command"
)

func TestDLQPublish(t *testing.T) {
	ctrl := gomock.NewController(t)
	writer := NewMockmessageWriter(ctrl)

	publisher := &DLQPublisher{
		writer: writer,
		topic:  testDLQTopic,
	}

	original := newConsumerMessage(10)
	original.Value = []byte("invalid json")
	original.Time = time.Now().UTC()
	original.Headers = []kafkago.Header{
		{
			Key:   "content-type",
			Value: []byte("application/json"),
		},
		{
			Key:   "dlq.reason",
			Value: []byte("old reason"),
		},
	}

	cause := errors.New("invalid JSON")

	writer.EXPECT().
		WriteMessages(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, msgs ...kafkago.Message) error {
			if len(msgs) != 1 {
				t.Fatal("expected one message")
			}

			message := msgs[0]

			if !bytes.Equal(message.Key, original.Key) {
				t.Error("original key was changed")
			}

			if !bytes.Equal(message.Value, original.Value) {
				t.Error("original payload was changed")
			}

			if !message.Time.Equal(original.Time) {
				t.Error("original timestamp was changed")
			}

			headers := make(map[string]string)

			for _, header := range message.Headers {
				if _, exists := headers[header.Key]; exists {
					t.Errorf("duplicate header: %s", header.Key)
				}

				headers[header.Key] = string(header.Value)
			}

			expected := map[string]string{
				"content-type":           "application/json",
				"dlq.reason":             testDLQReason,
				"dlq.error":              cause.Error(),
				"dlq.original_topic":     original.Topic,
				"dlq.original_partition": "1",
				"dlq.original_offset":    "10",
			}

			for key, value := range expected {
				if headers[key] != value {
					t.Errorf(
						"header %s = %q, want %q",
						key,
						headers[key],
						value,
					)
				}
			}

			if len(headers) != 7 {
				t.Errorf("unexpected number of headers: %d", len(headers))
			}

			occurredAt, err := time.Parse(
				time.RFC3339Nano,
				headers["dlq.occurred_at"],
			)
			if err != nil {
				t.Fatal(err)
			}

			if occurredAt.IsZero() {
				t.Error("occurred_at is empty")
			}

			return nil
		})

	err := publisher.Publish(
		context.Background(),
		original,
		testDLQReason,
		cause,
	)
	if err != nil {
		t.Fatal(err)
	}
}

func TestDLQPublishWriterError(t *testing.T) {
	ctrl := gomock.NewController(t)
	writer := NewMockmessageWriter(ctrl)

	publisher := &DLQPublisher{
		writer: writer,
		topic:  testDLQTopic,
	}

	expectedErr := errors.New("broker unavailable")

	writer.EXPECT().
		WriteMessages(gomock.Any(), gomock.Any()).
		Return(expectedErr)

	err := publisher.Publish(
		context.Background(),
		newConsumerMessage(10),
		testDLQReason,
		errors.New("invalid JSON"),
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestDLQPublishNilCause(t *testing.T) {
	ctrl := gomock.NewController(t)
	writer := NewMockmessageWriter(ctrl)

	publisher := &DLQPublisher{
		writer: writer,
		topic:  testDLQTopic,
	}

	writer.EXPECT().
		WriteMessages(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, msgs ...kafkago.Message) error {
			if len(msgs) != 1 {
				t.Fatal("expected one message")
			}

			found := false

			for _, header := range msgs[0].Headers {
				if header.Key == "dlq.error" {
					found = true

					if len(header.Value) != 0 {
						t.Error("expected empty error header")
					}
				}
			}

			if !found {
				t.Error("missing dlq.error header")
			}

			return nil
		})

	err := publisher.Publish(
		context.Background(),
		newConsumerMessage(10),
		testDLQReason,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
}

func TestNewDLQPublisher(t *testing.T) {
	publisher, err := NewDLQPublisher(
		[]string{testBroker},
		testDLQTopic,
	)
	if err != nil {
		t.Fatal(err)
	}

	if publisher.topic != testDLQTopic {
		t.Error("unexpected topic")
	}

	if err := publisher.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNewDLQPublisherInvalidConfig(t *testing.T) {
	tests := []struct {
		name    string
		brokers []string
		topic   string
	}{
		{
			name:  "missing brokers",
			topic: testDLQTopic,
		},
		{
			name:    "missing topic",
			brokers: []string{testBroker},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewDLQPublisher(tt.brokers, tt.topic)
			if err == nil {
				t.Error("expected configuration error")
			}
		})
	}
}

func TestDLQPublisherCloseError(t *testing.T) {
	ctrl := gomock.NewController(t)
	writer := NewMockmessageWriter(ctrl)

	publisher := &DLQPublisher{
		writer: writer,
		topic:  testDLQTopic,
	}

	expectedErr := errors.New("close failed")

	writer.EXPECT().Close().Return(expectedErr)

	if err := publisher.Close(); !errors.Is(err, expectedErr) {
		t.Errorf("expected %v, got %v", expectedErr, err)
	}
}
