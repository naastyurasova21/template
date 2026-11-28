package worker

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/naastyurasova21/template/internal/model"
)

type Pool struct {
	queue     Queue
	processor Processor
	workers   int
	logger    *slog.Logger
}

func New(
	queue Queue,
	processor Processor,
	workers int,
	logger *slog.Logger,
) (*Pool, error) {
	if workers <= 0 {
		return nil, fmt.Errorf("workers must be greater than 0")
	}

	return &Pool{
		queue:     queue,
		processor: processor,
		workers:   workers,
		logger:    logger,
	}, nil
}

func (p *Pool) Run(ctx context.Context) {
	var wg sync.WaitGroup

	for range p.workers {
		wg.Add(1)

		go func() {
			defer wg.Done()
			p.runWorker(ctx)
		}()
	}

	wg.Wait()
}

func (p *Pool) runWorker(ctx context.Context) {
	for {
		trip, err := p.queue.Take(ctx)
		if err != nil {
			if ctx.Err() == nil {
				p.logger.ErrorContext(ctx, "take position request failed", "err", err)
			}
			return
		}

		p.process(ctx, trip)
	}
}

func (p *Pool) process(ctx context.Context, trip model.StaleTrip) {
	defer p.queue.Done(trip.TripID)

	if err := p.processor.Process(ctx, trip); err != nil && ctx.Err() == nil {
		p.logger.ErrorContext(
			ctx,
			"process position request failed",
			"trip_id", trip.TripID,
			"err", err,
		)
	}
}
