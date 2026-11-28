package queue

import (
	"container/list"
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

type Queue struct {
	mu       sync.Mutex
	capacity int
	items    *list.List
	pending  map[uuid.UUID]*list.Element
	inFlight map[uuid.UUID]struct{}
	ready    chan struct{}
}

func New(capacity int) *Queue {
	if capacity <= 0 {
		panic("queue capacity must be positive")
	}

	return &Queue{
		capacity: capacity,
		items:    list.New(),
		pending:  make(map[uuid.UUID]*list.Element),
		inFlight: make(map[uuid.UUID]struct{}),
		ready:    make(chan struct{}, 1),
	}
}

func (q *Queue) Submit(trip model.StaleTrip) Result {
	q.mu.Lock()
	defer q.mu.Unlock()

	if _, exists := q.pending[trip.TripID]; exists {
		return ResultDuplicate
	}

	if _, exists := q.inFlight[trip.TripID]; exists {
		return ResultDuplicate
	}

	if q.items.Len() >= q.capacity {
		return ResultDropped
	}

	element := q.items.PushBack(trip)
	q.pending[trip.TripID] = element

	select {
	case q.ready <- struct{}{}:
	default:
	}

	return ResultQueued
}

func (q *Queue) Take(ctx context.Context) (model.StaleTrip, error) {
	for {
		if err := ctx.Err(); err != nil {
			return model.StaleTrip{}, err
		}

		q.mu.Lock()

		if element := q.items.Front(); element != nil {
			trip := element.Value.(model.StaleTrip)

			q.items.Remove(element)
			delete(q.pending, trip.TripID)
			q.inFlight[trip.TripID] = struct{}{}

			if q.items.Len() > 0 {
				select {
				case q.ready <- struct{}{}:
				default:
				}
			}

			q.mu.Unlock()
			return trip, nil
		}

		q.mu.Unlock()

		select {
		case <-ctx.Done():
			return model.StaleTrip{}, ctx.Err()
		case <-q.ready:
		}
	}
}

func (q *Queue) Done(tripID uuid.UUID) {
	q.mu.Lock()
	defer q.mu.Unlock()

	delete(q.inFlight, tripID)
}

func (q *Queue) Cancel(tripID uuid.UUID) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	element, exists := q.pending[tripID]
	if !exists {
		return false
	}

	q.items.Remove(element)
	delete(q.pending, tripID)

	return true
}

func (q *Queue) Size() int {
	q.mu.Lock()
	defer q.mu.Unlock()

	return q.items.Len()
}
