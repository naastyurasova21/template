package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/naastyurasova21/template/internal/model"
	"github.com/naastyurasova21/template/internal/worker/positions/queue"
)

func workerTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func waitForPool(t *testing.T, done <-chan struct{}) {
	t.Helper()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker pool did not stop")
	}
}

func TestPoolProcessesTasks(t *testing.T) {
	ctrl := gomock.NewController(t)
	processor := NewMockProcessor(ctrl)

	q := queue.New(2)

	first := model.StaleTrip{TripID: uuid.New()}
	second := model.StaleTrip{TripID: uuid.New()}

	q.Submit(first)
	q.Submit(second)

	processed := make(chan uuid.UUID, 2)

	processor.EXPECT().
		Process(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, trip model.StaleTrip) error {
			processed <- trip.TripID
			return nil
		}).
		Times(2)

	pool, err := New(q, processor, 2, workerTestLogger())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		pool.Run(ctx)
	}()

	received := make(map[uuid.UUID]bool)

	for range 2 {
		select {
		case tripID := <-processed:
			received[tripID] = true
		case <-time.After(2 * time.Second):
			t.Fatal("tasks were not processed")
		}
	}

	cancel()
	waitForPool(t, done)

	if !received[first.TripID] || !received[second.TripID] {
		t.Errorf("processed trips = %v", received)
	}

	if q.Size() != 0 {
		t.Errorf("queue size = %d, want 0", q.Size())
	}
}

func TestPoolLimitsConcurrency(t *testing.T) {
	const workers = 3
	const tasks = 6

	ctrl := gomock.NewController(t)
	processor := NewMockProcessor(ctrl)

	q := queue.New(tasks)

	for range tasks {
		q.Submit(model.StaleTrip{TripID: uuid.New()})
	}

	started := make(chan struct{}, tasks)
	completed := make(chan struct{}, tasks)
	release := make(chan struct{})

	var active atomic.Int32
	var maximum atomic.Int32

	processor.EXPECT().
		Process(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, _ model.StaleTrip) error {
			current := active.Add(1)
			defer active.Add(-1)

			for {
				previous := maximum.Load()
				if current <= previous {
					break
				}

				if maximum.CompareAndSwap(previous, current) {
					break
				}
			}

			started <- struct{}{}

			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}

			completed <- struct{}{}
			return nil
		}).
		Times(tasks)

	pool, err := New(q, processor, workers, workerTestLogger())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		pool.Run(ctx)
	}()

	for range workers {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			cancel()
			waitForPool(t, done)
			t.Fatal("not all workers started processing")
		}
	}

	close(release)

	for range tasks {
		select {
		case <-completed:
		case <-time.After(2 * time.Second):
			cancel()
			waitForPool(t, done)
			t.Fatal("not all tasks completed")
		}
	}

	cancel()
	waitForPool(t, done)

	if got := maximum.Load(); got != workers {
		t.Errorf("maximum concurrency = %d, want %d", got, workers)
	}
}

func TestPoolReleasesTaskAfterError(t *testing.T) {
	ctrl := gomock.NewController(t)
	processor := NewMockProcessor(ctrl)

	q := queue.New(1)
	trip := model.StaleTrip{TripID: uuid.New()}

	q.Submit(trip)

	processed := make(chan struct{}, 1)

	processor.EXPECT().
		Process(gomock.Any(), trip).
		DoAndReturn(func(_ context.Context, _ model.StaleTrip) error {
			processed <- struct{}{}
			return errors.New("push service unavailable")
		}).
		Times(1)

	pool, err := New(q, processor, 1, workerTestLogger())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		pool.Run(ctx)
	}()

	select {
	case <-processed:
	case <-time.After(2 * time.Second):
		t.Fatal("task was not processed")
	}

	cancel()
	waitForPool(t, done)

	if result := q.Submit(trip); result != queue.ResultQueued {
		t.Errorf("submit after error = %s, want queued", result)
	}
}

func TestPoolStopsOnCancel(t *testing.T) {
	ctrl := gomock.NewController(t)
	processor := NewMockProcessor(ctrl)

	q := queue.New(1)
	trip := model.StaleTrip{TripID: uuid.New()}

	q.Submit(trip)

	started := make(chan struct{})

	processor.EXPECT().
		Process(gomock.Any(), trip).
		DoAndReturn(func(ctx context.Context, _ model.StaleTrip) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		}).
		Times(1)

	pool, err := New(q, processor, 2, workerTestLogger())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		pool.Run(ctx)
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		cancel()
		waitForPool(t, done)
		t.Fatal("worker did not start processing")
	}

	cancel()
	waitForPool(t, done)

	if result := q.Submit(trip); result != queue.ResultQueued {
		t.Errorf("submit after shutdown = %s, want queued", result)
	}
}

func TestPoolRejectsInvalidWorkerCount(t *testing.T) {
	for _, count := range []int{0, -1} {
		pool, err := New(nil, nil, count, workerTestLogger())

		if err == nil {
			t.Errorf("workers = %d: expected error", count)
		}

		if pool != nil {
			t.Errorf("workers = %d: expected nil pool", count)
		}
	}
}

func TestPoolActiveWorkers(t *testing.T) {
	ctrl := gomock.NewController(t)
	processor := NewMockProcessor(ctrl)

	q := queue.New(2)

	started := make(chan struct{})
	release := make(chan struct{})

	processor.EXPECT().
		Process(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, _ model.StaleTrip) error {
			close(started)

			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}).
		Times(1)

	p, err := New(q, processor, 1, workerTestLogger())
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		p.Run(ctx)
	}()

	task := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	if result := q.Submit(task); result != queue.ResultQueued {
		t.Fatalf("submit: got %s", result)
	}

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("worker did not start processing")
	}

	if got := p.Active(); got != 1 {
		t.Fatalf("active workers: got %d, want 1", got)
	}

	close(release)

	deadline := time.After(time.Second)
	for p.Active() != 0 {
		select {
		case <-deadline:
			t.Fatal("active workers did not return to zero")
		default:
			runtime.Gosched()
		}
	}

	cancel()
	waitForPool(t, done)
}
