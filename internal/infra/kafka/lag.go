package kafka

import (
	"context"
	"fmt"
	"sync"
	"time"

	kafkago "github.com/segmentio/kafka-go"
)

const consumerLagInterval = 5 * time.Second

type lagTracker struct {
	client  offsetClient
	metrics ConsumerMetrics
	mu      sync.RWMutex
	offsets map[string]map[int]int64
}

func newLagTracker(
	client offsetClient,
	metrics ConsumerMetrics,
	assignments map[string][]kafkago.PartitionAssignment,
) *lagTracker {
	offsets := make(map[string]map[int]int64)

	for topic, partitions := range assignments {
		offsets[topic] = make(map[int]int64)

		for _, partition := range partitions {
			offsets[topic][partition.ID] = partition.Offset
		}
	}

	return &lagTracker{
		client:  client,
		metrics: metrics,
		offsets: offsets,
	}
}

func (l *lagTracker) update(offsets map[string]map[int]int64) {
	l.mu.Lock()
	defer l.mu.Unlock()

	for topic, partitions := range offsets {
		for partition, offset := range partitions {
			if current, exists := l.offsets[topic][partition]; exists {
				if offset > current {
					l.offsets[topic][partition] = offset
				}
			}
		}
	}
}

func (l *lagTracker) snapshot() map[string]map[int]int64 {
	l.mu.RLock()
	defer l.mu.RUnlock()

	result := make(map[string]map[int]int64, len(l.offsets))

	for topic, partitions := range l.offsets {
		result[topic] = make(map[int]int64, len(partitions))

		for partition, offset := range partitions {
			result[topic][partition] = offset
		}
	}

	return result
}

func (l *lagTracker) collect(ctx context.Context) error {
	offsets := l.snapshot()
	topics := make(map[string][]kafkago.OffsetRequest)

	for topic, partitions := range offsets {
		for partition := range partitions {
			topics[topic] = append(
				topics[topic],
				kafkago.FirstOffsetOf(partition),
				kafkago.LastOffsetOf(partition),
			)
		}
	}

	if len(topics) == 0 {
		l.metrics.RecordConsumerLag(ctx, 0)
		return nil
	}

	response, err := l.client.ListOffsets(
		ctx,
		&kafkago.ListOffsetsRequest{
			Topics: topics,
		},
	)
	if err != nil {
		return fmt.Errorf("list partition offsets: %w", err)
	}

	var total int64

	for topic, partitions := range offsets {
		for partition, committed := range partitions {
			found := false

			for _, available := range response.Topics[topic] {
				if available.Partition != partition {
					continue
				}

				if available.Error != nil {
					return fmt.Errorf(
						"list offsets for %s partition %d: %w",
						topic,
						partition,
						available.Error,
					)
				}

				total += calculatePartitionLag(committed, available)
				found = true
				break
			}

			if !found {
				return fmt.Errorf(
					"missing offsets for %s partition %d",
					topic,
					partition,
				)
			}
		}
	}

	l.metrics.RecordConsumerLag(ctx, total)

	return nil
}

func calculatePartitionLag(
	committed int64,
	available kafkago.PartitionOffsets,
) int64 {
	switch committed {
	case kafkago.FirstOffset:
		committed = available.FirstOffset
	case kafkago.LastOffset:
		committed = available.LastOffset
	}

	committed = max(committed, available.FirstOffset)

	return max(available.LastOffset-committed, 0)
}

type trackedCommitter struct {
	committer offsetCommitter
	tracker   *lagTracker
}

func (c *trackedCommitter) CommitOffsets(
	offsets map[string]map[int]int64,
) error {
	if err := c.committer.CommitOffsets(offsets); err != nil {
		return err
	}

	c.tracker.update(offsets)

	return nil
}

func (l *lagTracker) run(ctx context.Context) {
	ticker := time.NewTicker(consumerLagInterval)
	defer ticker.Stop()

	for {
		if ctx.Err() != nil {
			return
		}

		collectCtx, cancel := context.WithTimeout(
			ctx,
			consumerNetworkTimeout,
		)

		_ = l.collect(collectCtx)

		cancel()

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
