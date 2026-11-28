package processor

import (
	"context"
	"fmt"
	"time"

	"github.com/naastyurasova21/template/internal/model"
)

type Processor struct {
	repo       Repository
	push       PushClient
	staleAfter time.Duration
}

func New(repo Repository, push PushClient, staleAfter time.Duration) (*Processor, error) {
	if staleAfter <= 0 {
		return nil, fmt.Errorf("staleAfter must be greater than 0")
	}

	return &Processor{
		repo:       repo,
		push:       push,
		staleAfter: staleAfter,
	}, nil
}

func (p *Processor) Process(ctx context.Context, trip model.StaleTrip) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	stale, err := p.repo.IsPositionStale(ctx, trip.TripID, p.staleAfter)
	if err != nil {
		return fmt.Errorf("check trip position: %w", err)
	}

	if !stale {
		return nil
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := p.push.RequestPosition(ctx, trip.DriverID, trip.TripID); err != nil {
		return fmt.Errorf("request driver position: %w", err)
	}

	return nil
}
