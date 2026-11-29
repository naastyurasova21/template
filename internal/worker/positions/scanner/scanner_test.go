package scanner

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

type fakeRepository struct {
	trips      []model.StaleTrip
	err        error
	called     bool
	staleAfter time.Duration
	onCall     func()
}

func (f *fakeRepository) FindStaleTrips(
	_ context.Context,
	staleAfter time.Duration,
) ([]model.StaleTrip, error) {
	f.called = true
	f.staleAfter = staleAfter

	if f.onCall != nil {
		f.onCall()
	}

	return f.trips, f.err
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestScannerScanSuccess(t *testing.T) {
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

	repo := &fakeRepository{
		trips: []model.StaleTrip{first, second},
	}

	var submitted []model.StaleTrip

	submit := func(_ context.Context, trip model.StaleTrip) {
		submitted = append(submitted, trip)
	}

	scanner := New(repo, 5*time.Minute, time.Second, submit, testLogger())

	err := scanner.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}

	if !repo.called {
		t.Fatal("repository was not called")
	}

	if repo.staleAfter != 5*time.Minute {
		t.Errorf("staleAfter = %v, want 5m", repo.staleAfter)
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
	repo := &fakeRepository{
		trips: []model.StaleTrip{},
	}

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
	expectedErr := errors.New("database unavailable")

	repo := &fakeRepository{
		err: expectedErr,
	}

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
	repo := &fakeRepository{
		trips: []model.StaleTrip{
			{TripID: uuid.New()},
			{TripID: uuid.New()},
		},
	}

	ctx, cancel := context.WithCancel(context.Background())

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
	firstScan := make(chan struct{})

	repo := &fakeRepository{
		onCall: func() {
			select {
			case firstScan <- struct{}{}:
			default:
			}
		},
	}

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
	ticker := &fakeTicker{
		ticks:   make(chan time.Time),
		stopped: make(chan struct{}),
	}

	scanned := make(chan struct{}, 1)

	repo := &fakeRepository{
		onCall: func() {
			scanned <- struct{}{}
		},
	}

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
