//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=kafka

package kafka

import (
	"context"

	kafkago "github.com/segmentio/kafka-go"
)

type messageWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafkago.Message) error
	Close() error
}
