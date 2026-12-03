package processor

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/naastyurasova21/template/internal/model"
)

func TestProcessorStalePosition(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	push := NewMockPushClient(ctrl)

	trip := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	repo.EXPECT().
		IsPositionStale(gomock.Any(), trip.TripID, 5*time.Minute).
		Return(true, nil).
		Times(1)

	push.EXPECT().
		RequestPosition(gomock.Any(), trip.DriverID, trip.TripID).
		Return(nil).
		Times(1)

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := p.Process(context.Background(), trip); err != nil {
		t.Fatalf("Process: %v", err)
	}
}

func TestProcessorFreshPosition(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	push := NewMockPushClient(ctrl)

	trip := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	repo.EXPECT().
		IsPositionStale(gomock.Any(), trip.TripID, 5*time.Minute).
		Return(false, nil).
		Times(1)

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := p.Process(context.Background(), trip); err != nil {
		t.Fatalf("Process: %v", err)
	}
}

func TestProcessorRepositoryError(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	push := NewMockPushClient(ctrl)

	expectedErr := errors.New("database unavailable")
	trip := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	repo.EXPECT().
		IsPositionStale(gomock.Any(), trip.TripID, 5*time.Minute).
		Return(false, expectedErr).
		Times(1)

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	err = p.Process(context.Background(), trip)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("error = %v, want %v", err, expectedErr)
	}
}

func TestProcessorPushError(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	push := NewMockPushClient(ctrl)

	expectedErr := errors.New("push service unavailable")
	trip := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	repo.EXPECT().
		IsPositionStale(gomock.Any(), trip.TripID, 5*time.Minute).
		Return(true, nil).
		Times(1)

	push.EXPECT().
		RequestPosition(gomock.Any(), trip.DriverID, trip.TripID).
		Return(expectedErr).
		Times(1)

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	err = p.Process(context.Background(), trip)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("error = %v, want %v", err, expectedErr)
	}
}

func TestProcessorCanceledContext(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	push := NewMockPushClient(ctrl)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	err = p.Process(ctx, model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestProcessorCanceledAfterCheck(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockRepository(ctrl)
	push := NewMockPushClient(ctrl)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	trip := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	repo.EXPECT().
		IsPositionStale(gomock.Any(), trip.TripID, 5*time.Minute).
		DoAndReturn(func(_ context.Context, _ uuid.UUID, _ time.Duration) (bool, error) {
			cancel()
			return true, nil
		}).
		Times(1)

	p, err := New(repo, push, 5*time.Minute)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	err = p.Process(ctx, trip)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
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
