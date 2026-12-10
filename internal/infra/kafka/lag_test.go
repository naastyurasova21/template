package kafka

import (
	"context"
	"errors"
	"testing"

	kafkago "github.com/segmentio/kafka-go"
	"go.uber.org/mock/gomock"
)

func testAssignments() map[string][]kafkago.PartitionAssignment {
	return map[string][]kafkago.PartitionAssignment{
		testCommandsTopic: {
			{ID: 0, Offset: 7},
			{ID: 1, Offset: 5},
			{ID: 2, Offset: kafkago.FirstOffset},
		},
	}
}

func TestCalculatePartitionLag(t *testing.T) {
	tests := []struct {
		name      string
		committed int64
		first     int64
		last      int64
		want      int64
	}{
		{
			name:      "normal lag",
			committed: 7,
			first:     0,
			last:      10,
			want:      3,
		},
		{
			name:      "no lag",
			committed: 10,
			first:     0,
			last:      10,
			want:      0,
		},
		{
			name:      "first offset",
			committed: kafkago.FirstOffset,
			first:     5,
			last:      10,
			want:      5,
		},
		{
			name:      "last offset",
			committed: kafkago.LastOffset,
			first:     5,
			last:      10,
			want:      0,
		},
		{
			name:      "offset before retention boundary",
			committed: 2,
			first:     5,
			last:      10,
			want:      5,
		},
		{
			name:      "offset beyond end",
			committed: 15,
			first:     0,
			last:      10,
			want:      0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculatePartitionLag(
				tt.committed,
				kafkago.PartitionOffsets{
					FirstOffset: tt.first,
					LastOffset:  tt.last,
				},
			)

			if got != tt.want {
				t.Errorf("lag = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestLagTracker_Collect(t *testing.T) {
	ctrl := gomock.NewController(t)

	client := NewMockoffsetClient(ctrl)
	metrics := NewMockConsumerMetrics(ctrl)

	tracker := newLagTracker(
		client,
		metrics,
		testAssignments(),
	)

	client.EXPECT().
		ListOffsets(gomock.Any(), gomock.Any()).
		Return(&kafkago.ListOffsetsResponse{
			Topics: map[string][]kafkago.PartitionOffsets{
				testCommandsTopic: {
					{Partition: 0, FirstOffset: 0, LastOffset: 10},
					{Partition: 1, FirstOffset: 0, LastOffset: 10},
					{Partition: 2, FirstOffset: 0, LastOffset: 2},
				},
			},
		}, nil)

	metrics.EXPECT().
		RecordConsumerLag(gomock.Any(), int64(10))

	if err := tracker.collect(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestLagTracker_ClientError(t *testing.T) {
	ctrl := gomock.NewController(t)

	client := NewMockoffsetClient(ctrl)
	metrics := NewMockConsumerMetrics(ctrl)

	tracker := newLagTracker(
		client,
		metrics,
		testAssignments(),
	)

	expectedErr := errors.New("list offsets failed")

	client.EXPECT().
		ListOffsets(gomock.Any(), gomock.Any()).
		Return(nil, expectedErr)

	err := tracker.collect(context.Background())

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestLagTracker_PartitionError(t *testing.T) {
	ctrl := gomock.NewController(t)

	client := NewMockoffsetClient(ctrl)
	metrics := NewMockConsumerMetrics(ctrl)

	tracker := newLagTracker(
		client,
		metrics,
		map[string][]kafkago.PartitionAssignment{
			testCommandsTopic: {
				{ID: 0, Offset: 7},
			},
		},
	)

	expectedErr := errors.New("partition unavailable")

	client.EXPECT().
		ListOffsets(gomock.Any(), gomock.Any()).
		Return(&kafkago.ListOffsetsResponse{
			Topics: map[string][]kafkago.PartitionOffsets{
				testCommandsTopic: {
					{Partition: 0, Error: expectedErr},
				},
			},
		}, nil)

	err := tracker.collect(context.Background())

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestLagTracker_MissingPartition(t *testing.T) {
	ctrl := gomock.NewController(t)

	client := NewMockoffsetClient(ctrl)
	metrics := NewMockConsumerMetrics(ctrl)

	tracker := newLagTracker(
		client,
		metrics,
		testAssignments(),
	)

	client.EXPECT().
		ListOffsets(gomock.Any(), gomock.Any()).
		Return(&kafkago.ListOffsetsResponse{}, nil)

	if err := tracker.collect(context.Background()); err == nil {
		t.Error("expected missing partition error")
	}
}

func TestLagTracker_EmptyAssignments(t *testing.T) {
	ctrl := gomock.NewController(t)

	metrics := NewMockConsumerMetrics(ctrl)

	tracker := newLagTracker(
		NewMockoffsetClient(ctrl),
		metrics,
		nil,
	)

	metrics.EXPECT().
		RecordConsumerLag(gomock.Any(), int64(0))

	if err := tracker.collect(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestTrackedCommitter_Success(t *testing.T) {
	ctrl := gomock.NewController(t)

	committer := NewMockoffsetCommitter(ctrl)

	tracker := newLagTracker(nil, nil, testAssignments())

	tracked := &trackedCommitter{
		committer: committer,
		tracker:   tracker,
	}

	offsets := map[string]map[int]int64{
		testCommandsTopic: {
			0: 8,
			2: 1,
		},
	}

	committer.EXPECT().
		CommitOffsets(offsets).
		Return(nil)

	if err := tracked.CommitOffsets(offsets); err != nil {
		t.Fatal(err)
	}

	snapshot := tracker.snapshot()

	if snapshot[testCommandsTopic][0] != 8 {
		t.Error("partition 0 offset was not updated")
	}

	if snapshot[testCommandsTopic][2] != 1 {
		t.Error("partition 2 offset was not updated")
	}

	if snapshot[testCommandsTopic][1] != 5 {
		t.Error("unrelated partition offset was changed")
	}
}

func TestTrackedCommitter_Error(t *testing.T) {
	ctrl := gomock.NewController(t)

	committer := NewMockoffsetCommitter(ctrl)

	tracker := newLagTracker(nil, nil, testAssignments())

	tracked := &trackedCommitter{
		committer: committer,
		tracker:   tracker,
	}

	offsets := map[string]map[int]int64{
		testCommandsTopic: {
			0: 8,
		},
	}

	expectedErr := errors.New("offset commit failed")

	committer.EXPECT().
		CommitOffsets(offsets).
		Return(expectedErr)

	err := tracked.CommitOffsets(offsets)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if tracker.snapshot()[testCommandsTopic][0] != 7 {
		t.Error("offset changed after failed commit")
	}
}

func TestLagTracker_SnapshotIsolation(t *testing.T) {
	tracker := newLagTracker(nil, nil, testAssignments())

	snapshot := tracker.snapshot()
	snapshot[testCommandsTopic][0] = 100

	if tracker.snapshot()[testCommandsTopic][0] != 7 {
		t.Error("snapshot modified internal offsets")
	}
}

func TestLagTracker_RunCancelled(t *testing.T) {
	ctrl := gomock.NewController(t)

	tracker := newLagTracker(
		NewMockoffsetClient(ctrl),
		NewMockConsumerMetrics(ctrl),
		testAssignments(),
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	tracker.run(ctx)
}
