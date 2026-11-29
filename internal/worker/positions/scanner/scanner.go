package scanner

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"
)

type Ticker interface {
	Chan() <-chan time.Time
	Stop()
}

type realTicker struct {
	*time.Ticker
}

func (t realTicker) Chan() <-chan time.Time {
	return t.C
}

type Scanner struct {
	repo       Repository
	staleAfter time.Duration
	interval   time.Duration
	submit     SubmitFunc
	logger     *slog.Logger
	newTicker  func(time.Duration) Ticker
}

func New(
	repo Repository,
	staleAfter time.Duration,
	interval time.Duration,
	submit SubmitFunc,
	logger *slog.Logger,
) *Scanner {
	return &Scanner{
		repo:       repo,
		staleAfter: staleAfter,
		interval:   interval,
		submit:     submit,
		logger:     logger,
		newTicker: func(d time.Duration) Ticker {
			return realTicker{time.NewTicker(d)}
		},
	}
}

func (s *Scanner) Scan(ctx context.Context) error {
	ctx, span := otel.Tracer("trip-service").Start(ctx, "positions.scan")
	defer span.End()

	trips, err := s.repo.FindStaleTrips(ctx, s.staleAfter)
	if err != nil {
		span.RecordError(err)
		return err
	}

	for _, trip := range trips {
		if err := ctx.Err(); err != nil {
			span.RecordError(err)
			return err
		}

		trip.ScanSpanContext = trace.SpanContextFromContext(ctx)
		s.submit(ctx, trip)
	}

	return nil
}

func (s *Scanner) Run(ctx context.Context) {
	ticker := s.newTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.Chan():
			if err := s.Scan(ctx); err != nil && ctx.Err() == nil {
				s.logger.ErrorContext(ctx, "scan stale trips failed", "err", err)
			}
		}
	}
}
