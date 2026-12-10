package queue

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

type Result string

const (
	ResultQueued    Result = "queued"
	ResultDuplicate Result = "duplicate"
	ResultDropped   Result = "dropped"
)

type task struct {
	trip  model.StaleTrip
	state *taskState
}

type taskState struct {
	inFlight bool
}

type Queue struct {
	tasks   chan task
	mu      sync.Mutex
	pending map[uuid.UUID]*taskState
	size    int
}

func New(capacity int) *Queue {
	if capacity <= 0 {
		panic("queue capacity must be positive")
	}

	return &Queue{
		tasks:   make(chan task, capacity),
		pending: make(map[uuid.UUID]*taskState),
	}
}

func (q *Queue) Submit(trip model.StaleTrip) Result {
	q.mu.Lock()
	defer q.mu.Unlock()

	if _, exists := q.pending[trip.TripID]; exists {
		return ResultDuplicate
	}

	state := &taskState{}
	item := task{
		trip:  trip,
		state: state,
	}

	select {
	case q.tasks <- item:
		q.pending[trip.TripID] = state
		q.size++
		return ResultQueued
	default:
		return ResultDropped
	}
}

func (q *Queue) Take(ctx context.Context) (model.StaleTrip, error) {
	for {
		if err := ctx.Err(); err != nil {
			return model.StaleTrip{}, err
		}

		select {
		case <-ctx.Done():
			return model.StaleTrip{}, ctx.Err()

		case item := <-q.tasks:
			q.mu.Lock()

			state, exists := q.pending[item.trip.TripID]
			if !exists || state != item.state {
				q.mu.Unlock()
				continue
			}

			state.inFlight = true
			q.size--

			q.mu.Unlock()
			return item.trip, nil
		}
	}
}

func (q *Queue) Done(tripID uuid.UUID) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if state, exists := q.pending[tripID]; exists && state.inFlight {
		delete(q.pending, tripID)
	}
}

func (q *Queue) Cancel(tripID uuid.UUID) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	state, exists := q.pending[tripID]
	if !exists || state.inFlight {
		return false
	}

	delete(q.pending, tripID)
	q.size--

	return true
}

func (q *Queue) Size() int {
	q.mu.Lock()
	defer q.mu.Unlock()

	return q.size
}

func (q *Queue) Outstanding() int {
	q.mu.Lock()
	defer q.mu.Unlock()

	return len(q.pending)
}
