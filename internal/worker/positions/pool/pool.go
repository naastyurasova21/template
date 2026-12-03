package worker

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/naastyurasova21/template/internal/model"
)

type Pool struct {
	queue     Queue
	processor Processor
	workers   int
	logger    *slog.Logger
	active    atomic.Int64
	onPanic   func(context.Context)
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

func (p *Pool) SetPanicRecorder(record func(context.Context)) {
	p.onPanic = record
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
	p.active.Add(1)
	defer p.active.Add(-1)
	defer p.queue.Done(trip.TripID)

	options := []trace.SpanStartOption{}

	if trip.ScanSpanContext.IsValid() {
		options = append(options, trace.WithLinks(
			trace.Link{SpanContext: trip.ScanSpanContext},
		))
	}

	ctx, span := otel.Tracer("trip-service").Start(
		ctx,
		"positions.process",
		options...,
	)
	defer span.End()

	defer func() {
		if recovered := recover(); recovered != nil {
			err := fmt.Errorf("processor panic: %v", recovered)

			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())

			p.logger.ErrorContext(
				ctx,
				"process position request panic",
				"trip_id", trip.TripID,
				"err", err,
				"stack", string(debug.Stack()),
			)

			if p.onPanic != nil {
				p.onPanic(ctx)
			}
		}
	}()

	if err := p.processor.Process(ctx, trip); err != nil {
		span.RecordError(err)

		if ctx.Err() == nil {
			p.logger.WarnContext(
				ctx,
				"process position request failed",
				"trip_id", trip.TripID,
				"err", err,
			)
		}
	}
}

func (p *Pool) Active() int64 {
	return p.active.Load()
}
