package finish

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

type Usecase struct {
	repo    TripRepository
	tx      TxManager
	metrics Metrics
	logger  Logger
}

func New(repo TripRepository, tx TxManager, metrics Metrics, logger Logger) *Usecase {
	return &Usecase{repo: repo, tx: tx, metrics: metrics, logger: logger}
}

func (u *Usecase) Execute(ctx context.Context, id uuid.UUID) (*model.Trip, error) {
	var finished *model.Trip

	err := u.tx.Do(ctx, func(ctx context.Context) error {
		m, err := u.repo.GetByID(ctx, id)
		if err != nil {
			return err
		}

		domainTrip := modelToDomain(m)

		finishedAt := time.Now().UTC()

		if err := domainTrip.Finish(finishedAt); err != nil {
			return err
		}
		updatedTrip := domainToModel(domainTrip)
		updatedTrip.UpdatedAt = finishedAt

		finished, err = u.repo.Update(ctx, updatedTrip)
		return err
	})
	if err != nil {
		return nil, err
	}

	u.metrics.IncCompleted(ctx)
	u.logger.InfoContext(ctx, "trip completed",
		"trip_id", finished.ID.String(),
	)
	return finished, nil
}
