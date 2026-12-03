package create

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

type fakeRepository struct {
	saved  *model.TripPosition
	err    error
	called bool
}

func (f *fakeRepository) SavePosition(ctx context.Context, p model.TripPosition) (*model.TripPosition, error) {
	f.called = true
	if f.err != nil {
		return nil, f.err
	}
	f.saved = &p
	return f.saved, nil
}

type fakeTxManager struct {
	called bool
}

func (f *fakeTxManager) Do(ctx context.Context, fn func(context.Context) error) error {
	f.called = true
	return fn(ctx)
}

func TestExecuteSuccess(t *testing.T) {
	repo := &fakeRepository{}
	tx := &fakeTxManager{}
	uc := New(repo, tx, &cancelQueueStub{}, &positionMetricsStub{})

	input := Input{
		TripID:     uuid.New(),
		Latitude:   59.9343,
		Longitude:  30.3351,
		RecordedAt: time.Now().UTC(),
	}

	result, err := uc.Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	if result == nil {
		t.Fatal("expected saved position")
	}

	if !repo.called || !tx.called {
		t.Fatal("repository and transaction manager must be called")
	}

	if result.TripID != input.TripID {
		t.Errorf("TripID = %v, want %v", result.TripID, input.TripID)
	}

	if result.Latitude != input.Latitude || result.Longitude != input.Longitude {
		t.Fatal("saved coordinates do not match input")
	}
}

func TestExecuteValidationError(t *testing.T) {
	repo := &fakeRepository{}
	tx := &fakeTxManager{}
	uc := New(repo, tx, &cancelQueueStub{}, &positionMetricsStub{})

	input := Input{
		TripID:     uuid.New(),
		Latitude:   100,
		Longitude:  30,
		RecordedAt: time.Now().UTC(),
	}

	result, err := uc.Execute(context.Background(), input)
	if err == nil {
		t.Fatal("expected validation error")
	}

	if result != nil {
		t.Fatal("expected nil result")
	}

	if repo.called || tx.called {
		t.Fatal("repository and transaction must not be called on validation error")
	}
}

func TestExecuteRepositoryError(t *testing.T) {
	expectedErr := errors.New("database error")
	repo := &fakeRepository{err: expectedErr}
	tx := &fakeTxManager{}
	uc := New(repo, tx, &cancelQueueStub{}, &positionMetricsStub{})

	input := Input{
		TripID:     uuid.New(),
		Latitude:   59,
		Longitude:  30,
		RecordedAt: time.Now().UTC(),
	}

	result, err := uc.Execute(context.Background(), input)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("Execute() error = %v, want %v", err, expectedErr)
	}

	if result != nil {
		t.Fatal("expected nil result")
	}

	if !repo.called || !tx.called {
		t.Fatal("repository and transaction manager must be called")
	}
}
