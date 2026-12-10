package scanner

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/naastyurasova21/template/internal/model"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestScannerScanSuccess(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)

	first := model.StaleTrip{
		TripID:       uuid.New(),
		DriverID:     uuid.New(),
		LastActivity: time.Now().Add(-10 * time.Minute),
	}
	second := model.StaleTrip{
		TripID:       uuid.New(),
		DriverID:     uuid.New(),
		LastActivity: time.Now().Add(-8 * time.Minute),
	}

	repo.EXPECT().
		FindStaleTrips(gomock.Any(), 5*time.Minute).
		Return([]model.StaleTrip{first, second}, nil).
		Times(1)

	var submitted []model.StaleTrip

	submit := func(_ context.Context, trip model.StaleTrip) {
		submitted = append(submitted, trip)
	}

	scanner := New(repo, 5*time.Minute, time.Second, submit, testLogger())

	if err := scanner.Scan(context.Background()); err != nil {
		t.Fatalf("Scan: %v", err)
	}

	if len(submitted) != 2 {
		t.Fatalf("submitted = %d, want 2", len(submitted))
	}

	if submitted[0].TripID != first.TripID {
		t.Errorf("first submitted trip = %v, want %v", submitted[0].TripID, first.TripID)
	}

	if submitted[1].TripID != second.TripID {
		t.Errorf("second submitted trip = %v, want %v", submitted[1].TripID, second.TripID)
	}
}

func TestScannerScanEmpty(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)

	repo.EXPECT().
		FindStaleTrips(gomock.Any(), 5*time.Minute).
		Return([]model.StaleTrip{}, nil).
		Times(1)

	called := false

	submit := func(_ context.Context, _ model.StaleTrip) {
		called = true
	}

	scanner := New(repo, 5*time.Minute, time.Second, submit, testLogger())

	if err := scanner.Scan(context.Background()); err != nil {
		t.Fatalf("Scan: %v", err)
	}

	if called {
		t.Fatal("submit must not be called for empty results")
	}
}

func TestScannerScanRepositoryError(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	expectedErr := errors.New("database unavailable")

	repo.EXPECT().
		FindStaleTrips(gomock.Any(), 5*time.Minute).
		Return(nil, expectedErr).
		Times(1)

	called := false

	submit := func(_ context.Context, _ model.StaleTrip) {
		called = true
	}

	scanner := New(repo, 5*time.Minute, time.Second, submit, testLogger())

	err := scanner.Scan(context.Background())
	if !errors.Is(err, expectedErr) {
		t.Fatalf("error = %v, want %v", err, expectedErr)
	}

	if called {
		t.Fatal("submit must not be called when repository fails")
	}
}

func TestScannerScanCanceledContext(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)

	repo.EXPECT().
		FindStaleTrips(gomock.Any(), 5*time.Minute).
		Return([]model.StaleTrip{
			{TripID: uuid.New()},
			{TripID: uuid.New()},
		}, nil).
		Times(1)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	submitted := 0

	submit := func(_ context.Context, _ model.StaleTrip) {
		submitted++
		cancel()
	}

	scanner := New(repo, 5*time.Minute, time.Second, submit, testLogger())

	err := scanner.Scan(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}

	if submitted != 1 {
		t.Errorf("submitted = %d, want 1", submitted)
	}
}

func TestScannerRunStopsOnCancel(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	firstScan := make(chan struct{}, 1)

	repo.EXPECT().
		FindStaleTrips(gomock.Any(), 5*time.Minute).
		DoAndReturn(func(_ context.Context, _ time.Duration) ([]model.StaleTrip, error) {
			select {
			case firstScan <- struct{}{}:
			default:
			}
			return nil, nil
		}).
		AnyTimes()

	submit := func(_ context.Context, _ model.StaleTrip) {}

	scanner := New(repo, 5*time.Minute, 5*time.Millisecond, submit, testLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})

	go func() {
		defer close(done)
		scanner.Run(ctx)
	}()

	select {
	case <-firstScan:
	case <-time.After(time.Second):
		t.Fatal("scanner did not perform a scan")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scanner did not stop after context cancellation")
	}
}

type fakeTicker struct {
	ticks   chan time.Time
	stopped chan struct{}
}

func (f *fakeTicker) Chan() <-chan time.Time {
	return f.ticks
}

func (f *fakeTicker) Stop() {
	close(f.stopped)
}

func TestScannerRunWithFakeTicker(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)

	ticker := &fakeTicker{
		ticks:   make(chan time.Time),
		stopped: make(chan struct{}),
	}

	scanned := make(chan struct{}, 1)

	repo.EXPECT().
		FindStaleTrips(gomock.Any(), time.Minute).
		DoAndReturn(func(_ context.Context, _ time.Duration) ([]model.StaleTrip, error) {
			scanned <- struct{}{}
			return nil, nil
		}).
		Times(1)

	s := New(
		repo,
		time.Minute,
		time.Second,
		func(_ context.Context, _ model.StaleTrip) {},
		testLogger(),
	)

	ready := make(chan struct{})
	s.newTicker = func(_ time.Duration) Ticker {
		close(ready)
		return ticker
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Run(ctx)
	}()

	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("ticker was not created")
	}

	select {
	case ticker.ticks <- time.Now():
	case <-time.After(time.Second):
		t.Fatal("scanner did not receive tick")
	}

	select {
	case <-scanned:
	case <-time.After(time.Second):
		t.Fatal("scanner did not perform scan")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scanner did not stop")
	}

	select {
	case <-ticker.stopped:
	default:
		t.Fatal("ticker was not stopped")
	}
}
