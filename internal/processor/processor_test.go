package processor

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

type fakeRepository struct {
	stale      bool
	err        error
	called     bool
	tripID     uuid.UUID
	staleAfter time.Duration
	onCheck    func()
}

func (f *fakeRepository) IsPositionStale(
	_ context.Context,
	tripID uuid.UUID,
	staleAfter time.Duration,
) (bool, error) {
	f.called = true
	f.tripID = tripID
	f.staleAfter = staleAfter

	if f.onCheck != nil {
		f.onCheck()
	}

	return f.stale, f.err
}

type fakePushClient struct {
	called   bool
	driverID uuid.UUID
	tripID   uuid.UUID
	err      error
}

func (f *fakePushClient) RequestPosition(
	_ context.Context,
	driverID, tripID uuid.UUID,
) error {
	f.called = true
	f.driverID = driverID
	f.tripID = tripID

	return f.err
}

func TestProcessorStalePosition(t *testing.T) {
	trip := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	repo := &fakeRepository{stale: true}
	push := &fakePushClient{}

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := p.Process(context.Background(), trip); err != nil {
		t.Fatalf("Process: %v", err)
	}

	if !repo.called {
		t.Fatal("repository was not called")
	}

	if repo.tripID != trip.TripID {
		t.Errorf("repository trip ID = %v, want %v", repo.tripID, trip.TripID)
	}

	if repo.staleAfter != 5*time.Minute {
		t.Errorf("staleAfter = %v, want 5m", repo.staleAfter)
	}

	if !push.called {
		t.Fatal("push client was not called")
	}

	if push.driverID != trip.DriverID {
		t.Errorf("driver ID = %v, want %v", push.driverID, trip.DriverID)
	}

	if push.tripID != trip.TripID {
		t.Errorf("push trip ID = %v, want %v", push.tripID, trip.TripID)
	}
}

func TestProcessorFreshPosition(t *testing.T) {
	trip := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	repo := &fakeRepository{stale: false}
	push := &fakePushClient{}

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := p.Process(context.Background(), trip); err != nil {
		t.Fatalf("Process: %v", err)
	}

	if !repo.called {
		t.Fatal("repository was not called")
	}

	if push.called {
		t.Fatal("push must not be sent for a fresh position")
	}
}

func TestProcessorRepositoryError(t *testing.T) {
	expectedErr := errors.New("database unavailable")

	repo := &fakeRepository{err: expectedErr}
	push := &fakePushClient{}

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	err = p.Process(context.Background(), model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	})

	if !errors.Is(err, expectedErr) {
		t.Errorf("error = %v, want %v", err, expectedErr)
	}

	if push.called {
		t.Fatal("push must not be sent when repository fails")
	}
}

func TestProcessorPushError(t *testing.T) {
	expectedErr := errors.New("push service unavailable")

	repo := &fakeRepository{stale: true}
	push := &fakePushClient{err: expectedErr}

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	err = p.Process(context.Background(), model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	})

	if !errors.Is(err, expectedErr) {
		t.Errorf("error = %v, want %v", err, expectedErr)
	}

	if !push.called {
		t.Fatal("push client was not called")
	}
}

func TestProcessorCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	repo := &fakeRepository{stale: true}
	push := &fakePushClient{}

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	err = p.Process(ctx, model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}

	if repo.called || push.called {
		t.Fatal("canceled task must not access repository or push client")
	}
}

func TestProcessorCanceledAfterCheck(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	repo := &fakeRepository{
		stale:   true,
		onCheck: cancel,
	}
	push := &fakePushClient{}

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	err = p.Process(ctx, model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}

	if push.called {
		t.Fatal("push must not be sent after context cancellation")
	}
}

func TestProcessorInvalidStaleAfter(t *testing.T) {
	for _, duration := range []time.Duration{0, -time.Minute} {
		p, err := New(nil, nil, duration)

		if err == nil {
			t.Errorf("duration %v: expected error", duration)
		}

		if p != nil {
			t.Errorf("duration %v: expected nil processor", duration)
		}
	}
}
