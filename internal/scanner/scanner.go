package scanner

import (
	"context"
	"log/slog"
	"time"
)

type Scanner struct {
	repo       Repository
	staleAfter time.Duration
	interval   time.Duration
	submit     SubmitFunc
	logger     *slog.Logger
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
	}
}

func (s *Scanner) Scan(ctx context.Context) error {
	trips, err := s.repo.FindStaleTrips(ctx, s.staleAfter)
	if err != nil {
		return err
	}

	for _, trip := range trips {
		if err := ctx.Err(); err != nil {
			return err
		}

		s.submit(ctx, trip)
	}

	return nil
}

func (s *Scanner) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			if err := s.Scan(ctx); err != nil && ctx.Err() == nil {
				s.logger.ErrorContext(ctx, "scan stale trips failed", "err", err)
			}
		}
	}
}
