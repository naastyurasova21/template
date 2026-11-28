package create

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

type cancelRepoStub struct{}

func (cancelRepoStub) SavePosition(
	_ context.Context,
	position model.TripPosition,
) (*model.TripPosition, error) {
	return &position, nil
}

type cancelTxStub struct {
	commitErr error
}

func (tx cancelTxStub) Do(
	ctx context.Context,
	fn func(context.Context) error,
) error {
	if err := fn(ctx); err != nil {
		return err
	}

	return tx.commitErr
}

type cancelQueueStub struct {
	calls   int
	tripIDs []uuid.UUID
}

func (q *cancelQueueStub) Cancel(tripID uuid.UUID) bool {
	q.calls++
	q.tripIDs = append(q.tripIDs, tripID)

	return true
}

func TestExecuteCancelsQueueAfterCommit(t *testing.T) {
	tripID := uuid.New()
	queue := &cancelQueueStub{}

	uc := New(cancelRepoStub{}, cancelTxStub{}, queue)

	_, err := uc.Execute(context.Background(), Input{
		TripID:     tripID,
		Latitude:   55.75,
		Longitude:  37.62,
		RecordedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	if queue.calls != 1 {
		t.Fatalf("cancel calls: got %d, want 1", queue.calls)
	}

	if queue.tripIDs[0] != tripID {
		t.Fatalf("cancelled trip: got %s, want %s", queue.tripIDs[0], tripID)
	}
}

func TestExecuteDoesNotCancelQueueAfterRollback(t *testing.T) {
	queue := &cancelQueueStub{}
	commitErr := errors.New("transaction commit failed")

	uc := New(
		cancelRepoStub{},
		cancelTxStub{commitErr: commitErr},
		queue,
	)

	_, err := uc.Execute(context.Background(), Input{
		TripID:     uuid.New(),
		Latitude:   55.75,
		Longitude:  37.62,
		RecordedAt: time.Now().UTC(),
	})

	if !errors.Is(err, commitErr) {
		t.Fatalf("expected commit error, got %v", err)
	}

	if queue.calls != 0 {
		t.Fatalf("cancel calls: got %d, want 0", queue.calls)
	}
}
