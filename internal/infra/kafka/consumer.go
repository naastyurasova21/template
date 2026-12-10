package kafka

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	defaultConsumerParallelism = 4
	messageProcessingTimeout   = 15 * time.Second
	consumerNetworkTimeout     = 5 * time.Second
)

type Consumer struct {
	brokers  []string
	topic    string
	groupID  string
	handler  MessageHandler
	sem      chan struct{}
	commitMu sync.Mutex
	metrics  ConsumerMetrics
}

func NewConsumer(
	brokers []string,
	topic string,
	groupID string,
	handler MessageHandler,
) *Consumer {
	return &Consumer{
		brokers: brokers,
		topic:   topic,
		groupID: groupID,
		handler: handler,
		sem:     make(chan struct{}, defaultConsumerParallelism),
	}
}

func (c *Consumer) WithMetrics(metrics ConsumerMetrics) *Consumer {
	c.metrics = metrics
	return c
}

func (c *Consumer) Run(ctx context.Context) (runErr error) {
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	group, err := kafkago.NewConsumerGroup(kafkago.ConsumerGroupConfig{
		ID:                    c.groupID,
		Brokers:               c.brokers,
		Topics:                []string{c.topic},
		StartOffset:           kafkago.FirstOffset,
		WatchPartitionChanges: true,
		Timeout:               consumerNetworkTimeout,
	})
	if err != nil {
		return fmt.Errorf("create consumer group: %w", err)
	}

	defer func() {
		runErr = errors.Join(runErr, group.Close())
	}()

	for {
		generation, err := group.Next(runCtx)
		if err != nil {
			if cause := context.Cause(runCtx); cause != nil {
				if errors.Is(cause, context.Canceled) {
					return nil
				}
				return cause
			}

			if errors.Is(err, kafkago.RebalanceInProgress) {
				continue
			}

			return fmt.Errorf("get consumer generation: %w", err)
		}
		var committer offsetCommitter = generation

		if c.metrics != nil {
			tracker := newLagTracker(
				&kafkago.Client{
					Addr:    kafkago.TCP(c.brokers...),
					Timeout: consumerNetworkTimeout,
				},
				c.metrics,
				generation.Assignments,
			)

			committer = &trackedCommitter{
				committer: generation,
				tracker:   tracker,
			}

			generation.Start(func(genCtx context.Context) {
				tracker.run(genCtx)
			})
		}

		for topic, assignments := range generation.Assignments {
			for _, assignment := range assignments {
				generation.Start(func(genCtx context.Context) {
					if genCtx.Err() != nil {
						return
					}

					reader := kafkago.NewReader(kafkago.ReaderConfig{
						Brokers:       c.brokers,
						Topic:         topic,
						Partition:     assignment.ID,
						QueueCapacity: 1,
						MinBytes:      1,
						MaxBytes:      10e6,
						MaxWait:       time.Second,
					})

					err := c.runPartition(
						genCtx,
						reader,
						committer,
						assignment.Offset,
					)
					if err != nil && genCtx.Err() == nil {
						cancel(fmt.Errorf(
							"consume %s partition %d: %w",
							topic,
							assignment.ID,
							err,
						))
					}
				})
			}
		}
	}
}

func (c *Consumer) runPartition(
	ctx context.Context,
	reader messageReader,
	committer offsetCommitter,
	offset int64,
) (runErr error) {
	defer func() {
		runErr = errors.Join(runErr, reader.Close())
	}()

	if err := reader.SetOffset(offset); err != nil {
		return fmt.Errorf("set partition offset: %w", err)
	}

	for {
		if ctx.Err() != nil {
			return nil
		}

		message, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}

			return fmt.Errorf("fetch message: %w", err)
		}

		select {
		case <-ctx.Done():
			return nil
		case c.sem <- struct{}{}:
		}

		if ctx.Err() != nil {
			<-c.sem
			return nil
		}

		err = c.processMessage(ctx, committer, message)

		<-c.sem

		if err != nil {
			return err
		}
	}
}

func (c *Consumer) processMessage(
	ctx context.Context,
	committer offsetCommitter,
	message kafkago.Message,
) error {
	carrier := propagation.MapCarrier{}

	for _, header := range message.Headers {
		carrier.Set(header.Key, string(header.Value))
	}

	ctx = otel.GetTextMapPropagator().Extract(ctx, carrier)

	processCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		messageProcessingTimeout,
	)
	defer cancel()

	processCtx, span := otel.Tracer("trip-service").Start(
		processCtx,
		"kafka.consume",
		trace.WithSpanKind(trace.SpanKindConsumer),
	)
	defer span.End()

	span.SetAttributes(
		attribute.String("messaging.system", "kafka"),
		attribute.String("messaging.destination.name", message.Topic),
		attribute.String("messaging.operation", "process"),
		attribute.Int("messaging.kafka.partition", message.Partition),
		attribute.Int64("messaging.kafka.offset", message.Offset),
	)

	if err := c.handler.HandleMessage(processCtx, message); err != nil {
		err = fmt.Errorf("handle message: %w", err)
		span.RecordError(err)
		span.SetStatus(otelcodes.Error, err.Error())

		return err
	}

	c.commitMu.Lock()
	defer c.commitMu.Unlock()

	err := committer.CommitOffsets(map[string]map[int]int64{
		message.Topic: {
			message.Partition: message.Offset + 1,
		},
	})
	if err != nil {
		err = fmt.Errorf("commit offset: %w", err)
		span.RecordError(err)
		span.SetStatus(otelcodes.Error, err.Error())

		return err
	}

	return nil
}
