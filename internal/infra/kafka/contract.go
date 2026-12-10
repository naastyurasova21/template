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

type messageReader interface {
	FetchMessage(ctx context.Context) (kafkago.Message, error)
	SetOffset(offset int64) error
	Close() error
}

type offsetCommitter interface {
	CommitOffsets(offsets map[string]map[int]int64) error
}

type MessageHandler interface {
	HandleMessage(ctx context.Context, message kafkago.Message) error
}

type ConsumerMetrics interface {
	RecordConsumerLag(ctx context.Context, lag int64)
}

type offsetClient interface {
	ListOffsets(
		ctx context.Context,
		req *kafkago.ListOffsetsRequest,
	) (*kafkago.ListOffsetsResponse, error)
}
