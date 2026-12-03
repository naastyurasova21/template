package create

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/model"
)

type Usecase struct {
	repo    TripRepository
	tx      TxManager
	queue   PositionQueue
	metrics PositionMetrics
}

func New(
	repo TripRepository,
	tx TxManager,
	queue PositionQueue,
	metrics PositionMetrics,
) *Usecase {
	return &Usecase{
		repo:    repo,
		tx:      tx,
		queue:   queue,
		metrics: metrics,
	}
}

type Input struct {
	TripID     uuid.UUID
	Latitude   float64
	Longitude  float64
	RecordedAt time.Time
}

func (u *Usecase) Execute(ctx context.Context, in Input) (*model.TripPosition, error) {
	now := time.Now().UTC()

	position, err := trip.NewPosition(
		in.TripID,
		in.Latitude,
		in.Longitude,
		in.RecordedAt,
		now,
	)
	if err != nil {
		return nil, err
	}

	m := model.TripPosition{
		TripID:     position.TripID,
		Latitude:   position.Latitude,
		Longitude:  position.Longitude,
		RecordedAt: position.RecordedAt,
		CreatedAt:  position.CreatedAt,
	}

	var saved *model.TripPosition

	err = u.tx.Do(ctx, func(ctx context.Context) error {
		var saveErr error
		saved, saveErr = u.repo.SavePosition(ctx, m)
		return saveErr
	})
	if err != nil {
		return nil, err
	}

	if u.queue.Cancel(in.TripID) {
		u.metrics.IncPositionRequest(ctx, "cancelled")
	}

	u.metrics.IncPositionSaved(ctx)

	return saved, nil
}
