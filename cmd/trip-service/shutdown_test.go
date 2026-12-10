package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type testQueue struct {
	outstanding atomic.Int64
}

func (q *testQueue) Outstanding() int {
	return int(q.outstanding.Load())
}

func TestStopPositionsSuccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	scannerDone := make(chan struct{})
	workersDone := make(chan struct{})

	var scannerStopped atomic.Bool
	var workersStopped atomic.Bool

	stopScanner := func() {
		scannerStopped.Store(true)
		close(scannerDone)
	}

	stopWorkers := func() {
		if !scannerStopped.Load() {
			t.Error("workers stopped before scanner")
		}

		workersStopped.Store(true)
		close(workersDone)
	}

	q := &testQueue{}

	err := stopPositions(
		ctx,
		stopScanner,
		scannerDone,
		q,
		stopWorkers,
		workersDone,
	)
	if err != nil {
		t.Fatalf("stop positions: %v", err)
	}

	if !scannerStopped.Load() {
		t.Fatal("scanner was not stopped")
	}

	if !workersStopped.Load() {
		t.Fatal("workers were not stopped")
	}
}

func TestWaitForQueueDrains(t *testing.T) {
	q := &testQueue{}
	q.outstanding.Store(2)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	timer := time.AfterFunc(40*time.Millisecond, func() {
		q.outstanding.Store(0)
	})
	defer timer.Stop()

	if err := waitForQueue(ctx, q); err != nil {
		t.Fatalf("wait for queue: %v", err)
	}

	if got := q.Outstanding(); got != 0 {
		t.Fatalf("outstanding: got %d, want 0", got)
	}
}

func TestStopPositionsQueueTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	scannerDone := make(chan struct{})
	workersDone := make(chan struct{})

	q := &testQueue{}
	q.outstanding.Store(1)

	var workersStopped atomic.Bool

	err := stopPositions(
		ctx,
		func() { close(scannerDone) },
		scannerDone,
		q,
		func() {
			workersStopped.Store(true)
			close(workersDone)
		},
		workersDone,
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}

	if !workersStopped.Load() {
		t.Fatal("workers were not asked to stop")
	}
}

func TestStopPositionsScannerTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	scannerDone := make(chan struct{})
	workersDone := make(chan struct{})

	var scannerStopped atomic.Bool
	var workersStopped atomic.Bool

	err := stopPositions(
		ctx,
		func() {
			scannerStopped.Store(true)
		},
		scannerDone,
		&testQueue{},
		func() {
			workersStopped.Store(true)
			close(workersDone)
		},
		workersDone,
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}

	if !scannerStopped.Load() {
		t.Fatal("scanner was not asked to stop")
	}

	if !workersStopped.Load() {
		t.Fatal("workers were not asked to stop")
	}
}
