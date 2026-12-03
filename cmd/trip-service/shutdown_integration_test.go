package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
	worker "github.com/naastyurasova21/template/internal/worker/positions/pool"
	"github.com/naastyurasova21/template/internal/worker/positions/queue"
)

type shutdownProcessor struct {
	process func(context.Context, model.StaleTrip) error
}

func (p shutdownProcessor) Process(ctx context.Context, trip model.StaleTrip) error {
	return p.process(ctx, trip)
}

func startTestWorkers(
	t *testing.T,
	q *queue.Queue,
	processor shutdownProcessor,
	workers int,
) (context.CancelFunc, <-chan struct{}) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	pool, err := worker.New(q, processor, workers, logger)
	if err != nil {
		cancel()
		t.Fatalf("create worker pool: %v", err)
	}

	done := make(chan struct{})

	go func() {
		defer close(done)
		pool.Run(ctx)
	}()

	return cancel, done
}

func TestShutdownDrainsRealQueue(t *testing.T) {
	q := queue.New(5)

	started := make(chan struct{})
	release := make(chan struct{})

	var processed atomic.Int64

	processor := shutdownProcessor{
		process: func(ctx context.Context, _ model.StaleTrip) error {
			if processed.Add(1) == 1 {
				close(started)
			}

			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}

	stopWorkers, workersDone := startTestWorkers(t, q, processor, 1)
	defer stopWorkers()

	for range 3 {
		result := q.Submit(model.StaleTrip{
			TripID:   uuid.New(),
			DriverID: uuid.New(),
		})

		if result != queue.ResultQueued {
			t.Fatalf("submit: got %s", result)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("worker did not start")
	}

	scannerDone := make(chan struct{})

	shutdownDone := make(chan error, 1)

	go func() {
		shutdownDone <- stopPositions(
			ctx,
			func() { close(scannerDone) },
			scannerDone,
			q,
			stopWorkers,
			workersDone,
		)
	}()

	select {
	case err := <-shutdownDone:
		t.Fatalf("shutdown finished before tasks: %v", err)
	case <-time.After(30 * time.Millisecond):
	}

	close(release)

	select {
	case err := <-shutdownDone:
		if err != nil {
			t.Fatalf("shutdown: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("shutdown timeout: %v", ctx.Err())
	}

	if got := processed.Load(); got != 3 {
		t.Fatalf("processed tasks: got %d, want 3", got)
	}

	if got := q.Outstanding(); got != 0 {
		t.Fatalf("outstanding tasks: got %d, want 0", got)
	}

	select {
	case <-workersDone:
	default:
		t.Fatal("worker pool did not stop")
	}
}

func TestShutdownCancelsLongRunningWorker(t *testing.T) {
	q := queue.New(2)

	started := make(chan struct{})
	finished := make(chan struct{})

	processor := shutdownProcessor{
		process: func(ctx context.Context, _ model.StaleTrip) error {
			close(started)
			defer close(finished)

			<-ctx.Done()

			return ctx.Err()
		},
	}

	stopWorkers, workersDone := startTestWorkers(t, q, processor, 1)
	defer stopWorkers()

	if result := q.Submit(model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}); result != queue.ResultQueued {
		t.Fatalf("submit: got %s", result)
	}

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("worker did not start")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()

	scannerDone := make(chan struct{})

	err := stopPositions(
		ctx,
		func() { close(scannerDone) },
		scannerDone,
		q,
		stopWorkers,
		workersDone,
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}

	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("processor did not stop after cancellation")
	}

	select {
	case <-workersDone:
	case <-time.After(time.Second):
		t.Fatal("worker pool did not stop after cancellation")
	}
}
