package list

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	domaintrip "github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/model"
)

type fakeRepository struct {
	positions []model.TripPosition
	err       error
	called    bool
	tripID    uuid.UUID
}

func (f *fakeRepository) ListPositions(_ context.Context, tripID uuid.UUID) ([]model.TripPosition, error) {
	f.called = true
	f.tripID = tripID

	return f.positions, f.err
}

func TestUsecase_ExecuteSuccess(t *testing.T) {
	tripID := uuid.New()
	now := time.Now().UTC()

	expected := []model.TripPosition{
		{
			ID:         1,
			TripID:     tripID,
			Latitude:   55.75,
			Longitude:  37.61,
			RecordedAt: now,
		},
	}

	repo := &fakeRepository{positions: expected}
	uc := New(repo)

	positions, err := uc.Execute(context.Background(), tripID)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if !repo.called {
		t.Fatal("repository was not called")
	}

	if repo.tripID != tripID {
		t.Errorf("trip ID = %v, want %v", repo.tripID, tripID)
	}

	if len(positions) != 1 || positions[0].ID != expected[0].ID {
		t.Errorf("positions = %v, want %v", positions, expected)
	}
}

func TestUsecase_ExecuteEmpty(t *testing.T) {
	tripID := uuid.New()
	repo := &fakeRepository{
		positions: []model.TripPosition{},
	}
	uc := New(repo)

	positions, err := uc.Execute(context.Background(), tripID)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if positions == nil || len(positions) != 0 {
		t.Errorf("positions = %v, want empty slice", positions)
	}
}

func TestUsecase_ExecuteNotFound(t *testing.T) {
	tripID := uuid.New()
	repo := &fakeRepository{
		err: domaintrip.ErrTripNotFound,
	}
	uc := New(repo)

	_, err := uc.Execute(context.Background(), tripID)
	if !errors.Is(err, domaintrip.ErrTripNotFound) {
		t.Errorf("error = %v, want ErrTripNotFound", err)
	}
}
