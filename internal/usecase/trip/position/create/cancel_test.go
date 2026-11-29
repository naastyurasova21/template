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
	calls       int
	tripIDs     []uuid.UUID
	returnFalse bool
}

func (q *cancelQueueStub) Cancel(tripID uuid.UUID) bool {
	q.calls++
	q.tripIDs = append(q.tripIDs, tripID)

	return !q.returnFalse
}

func TestExecuteCancelsQueueAfterCommit(t *testing.T) {
	tripID := uuid.New()
	queue := &cancelQueueStub{}
	metrics := &positionMetricsStub{}

	uc := New(cancelRepoStub{}, cancelTxStub{}, queue, metrics)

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

	if metrics.calls != 1 {
		t.Fatalf("metrics calls: got %d, want 1", metrics.calls)
	}
	if metrics.requestCalls != 1 {
		t.Fatalf("request metrics calls: got %d, want 1", metrics.requestCalls)
	}

	if len(metrics.requestResults) != 1 || metrics.requestResults[0] != "cancelled" {
		t.Fatalf("request results: got %v, want [cancelled]", metrics.requestResults)
	}
}

func TestExecuteDoesNotCancelQueueAfterRollback(t *testing.T) {
	queue := &cancelQueueStub{}
	commitErr := errors.New("transaction commit failed")
	metrics := &positionMetricsStub{}
	uc := New(
		cancelRepoStub{},
		cancelTxStub{commitErr: commitErr},
		queue, metrics,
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
	if metrics.calls != 0 {
		t.Fatalf("metrics calls after rollback: got %d, want 0", metrics.calls)
	}
	if metrics.requestCalls != 0 {
		t.Fatalf("request metrics calls after rollback: got %d, want 0", metrics.requestCalls)
	}
}

type positionMetricsStub struct {
	calls          int
	requestCalls   int
	requestResults []string
}

func (m *positionMetricsStub) IncPositionSaved(_ context.Context) {
	m.calls++
}

func (m *positionMetricsStub) IncPositionRequest(_ context.Context, result string) {
	m.requestCalls++
	m.requestResults = append(m.requestResults, result)
}

func TestExecuteDoesNotRecordCancelledWhenQueueCancelFails(t *testing.T) {
	queue := &cancelQueueStub{returnFalse: true}
	metrics := &positionMetricsStub{}
	uc := New(cancelRepoStub{}, cancelTxStub{}, queue, metrics)

	_, err := uc.Execute(context.Background(), Input{
		TripID:     uuid.New(),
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

	if metrics.requestCalls != 0 {
		t.Fatalf("cancelled metrics calls: got %d, want 0", metrics.requestCalls)
	}

	if metrics.calls != 1 {
		t.Fatalf("positions saved calls: got %d, want 1", metrics.calls)
	}
}
