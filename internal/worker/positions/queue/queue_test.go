package queue

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

func newTrip() model.StaleTrip {
	return model.StaleTrip{
		TripID:       uuid.New(),
		DriverID:     uuid.New(),
		LastActivity: time.Now().Add(-10 * time.Minute),
	}
}

func TestQueueSubmitAndTake(t *testing.T) {
	q := New(2)

	first := newTrip()
	second := newTrip()

	if result := q.Submit(first); result != ResultQueued {
		t.Fatalf("first submit = %s, want queued", result)
	}

	if result := q.Submit(second); result != ResultQueued {
		t.Fatalf("second submit = %s, want queued", result)
	}

	if q.Size() != 2 {
		t.Fatalf("size = %d, want 2", q.Size())
	}

	ctx := context.Background()

	gotFirst, err := q.Take(ctx)
	if err != nil {
		t.Fatalf("first take: %v", err)
	}

	gotSecond, err := q.Take(ctx)
	if err != nil {
		t.Fatalf("second take: %v", err)
	}

	if gotFirst.TripID != first.TripID {
		t.Errorf("first trip = %v, want %v", gotFirst.TripID, first.TripID)
	}

	if gotSecond.TripID != second.TripID {
		t.Errorf("second trip = %v, want %v", gotSecond.TripID, second.TripID)
	}

	if q.Size() != 0 {
		t.Errorf("size = %d, want 0", q.Size())
	}

	q.Done(first.TripID)
	q.Done(second.TripID)
}

func TestQueueDuplicate(t *testing.T) {
	q := New(2)
	trip := newTrip()

	if result := q.Submit(trip); result != ResultQueued {
		t.Fatalf("submit = %s, want queued", result)
	}

	if result := q.Submit(trip); result != ResultDuplicate {
		t.Errorf("pending duplicate = %s, want duplicate", result)
	}

	taken, err := q.Take(context.Background())
	if err != nil {
		t.Fatalf("take: %v", err)
	}

	if result := q.Submit(trip); result != ResultDuplicate {
		t.Errorf("in-flight duplicate = %s, want duplicate", result)
	}

	q.Done(taken.TripID)

	if result := q.Submit(trip); result != ResultQueued {
		t.Errorf("submit after Done = %s, want queued", result)
	}
}

func TestQueueFull(t *testing.T) {
	q := New(1)

	if result := q.Submit(newTrip()); result != ResultQueued {
		t.Fatalf("first submit = %s, want queued", result)
	}

	if result := q.Submit(newTrip()); result != ResultDropped {
		t.Errorf("full queue result = %s, want dropped", result)
	}

	if q.Size() != 1 {
		t.Errorf("size = %d, want 1", q.Size())
	}
}

func TestQueueCancel(t *testing.T) {
	q := New(2)

	first := newTrip()
	second := newTrip()

	q.Submit(first)
	q.Submit(second)

	if !q.Cancel(first.TripID) {
		t.Fatal("expected pending task to be canceled")
	}

	if q.Cancel(first.TripID) {
		t.Fatal("task must not be canceled twice")
	}

	if q.Size() != 1 {
		t.Fatalf("size = %d, want 1", q.Size())
	}

	taken, err := q.Take(context.Background())
	if err != nil {
		t.Fatalf("take: %v", err)
	}

	if taken.TripID != second.TripID {
		t.Errorf("taken trip = %v, want %v", taken.TripID, second.TripID)
	}

	if q.Cancel(second.TripID) {
		t.Error("in-flight task must not be canceled as pending")
	}

	q.Done(second.TripID)
}

func TestQueueTakeCanceledContext(t *testing.T) {
	q := New(1)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := q.Take(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func TestQueueTakeWaitsAndStops(t *testing.T) {
	q := New(1)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		_, err := q.Take(ctx)
		done <- err
	}()

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Take did not stop after cancellation")
	}
}

func TestQueueConcurrentSubmit(t *testing.T) {
	const workers = 50

	q := New(workers)
	trip := newTrip()

	var wg sync.WaitGroup

	results := make(chan Result, workers)

	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()
			results <- q.Submit(trip)
		}()
	}

	wg.Wait()
	close(results)

	queued := 0
	duplicates := 0

	for result := range results {
		switch result {
		case ResultQueued:
			queued++
		case ResultDuplicate:
			duplicates++
		default:
			t.Errorf("unexpected result: %s", result)
		}
	}

	if queued != 1 {
		t.Errorf("queued = %d, want 1", queued)
	}

	if duplicates != workers-1 {
		t.Errorf("duplicates = %d, want %d", duplicates, workers-1)
	}

	if q.Size() != 1 {
		t.Errorf("size = %d, want 1", q.Size())
	}
}

func TestQueueMultipleWaitingWorkers(t *testing.T) {
	const workers = 5

	q := New(workers)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{}, workers)
	results := make(chan model.StaleTrip, workers)
	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)

		go func() {
			defer wg.Done()
			started <- struct{}{}

			trip, err := q.Take(ctx)
			if err == nil {
				results <- trip
				q.Done(trip.TripID)
			}
		}()
	}

	for range workers {
		<-started
	}

	for range workers {
		if result := q.Submit(newTrip()); result != ResultQueued {
			t.Fatalf("submit = %s, want queued", result)
		}
	}

	for range workers {
		select {
		case <-results:
		case <-time.After(time.Second):
			cancel()
			wg.Wait()
			t.Fatal("not all workers received a task")
		}
	}

	cancel()
	wg.Wait()
}

func TestCancelThenResubmitSkipsOldTask(t *testing.T) {
	q := New(3)
	tripID := uuid.New()

	first := model.StaleTrip{
		TripID:   tripID,
		DriverID: uuid.New(),
	}

	second := model.StaleTrip{
		TripID:   tripID,
		DriverID: uuid.New(),
	}

	if got := q.Submit(first); got != ResultQueued {
		t.Fatalf("first submit: got %q", got)
	}

	if !q.Cancel(tripID) {
		t.Fatal("expected pending task to be cancelled")
	}

	if got := q.Submit(second); got != ResultQueued {
		t.Fatalf("second submit: got %q", got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	got, err := q.Take(ctx)
	if err != nil {
		t.Fatalf("take: %v", err)
	}

	if got.DriverID != second.DriverID {
		t.Fatalf("got driver %s, want %s", got.DriverID, second.DriverID)
	}

	q.Done(tripID)

	if got := q.Size(); got != 0 {
		t.Fatalf("queue size: got %d, want 0", got)
	}
}

func TestOutstandingIncludesInFlightTasks(t *testing.T) {
	q := New(2)

	trip := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	if got := q.Submit(trip); got != ResultQueued {
		t.Fatalf("submit: got %q, want %q", got, ResultQueued)
	}

	if got := q.Outstanding(); got != 1 {
		t.Fatalf("outstanding before take: got %d, want 1", got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	_, err := q.Take(ctx)
	if err != nil {
		t.Fatalf("take: %v", err)
	}

	if got := q.Size(); got != 0 {
		t.Fatalf("waiting tasks: got %d, want 0", got)
	}

	if got := q.Outstanding(); got != 1 {
		t.Fatalf("outstanding during processing: got %d, want 1", got)
	}

	q.Done(trip.TripID)

	if got := q.Outstanding(); got != 0 {
		t.Fatalf("outstanding after done: got %d, want 0", got)
	}
}
