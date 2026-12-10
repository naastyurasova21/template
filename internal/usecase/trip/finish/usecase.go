package finish

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
	"github.com/naastyurasova21/template/internal/model/events"
)

const publishTimeout = 5 * time.Second

type Usecase struct {
	repo      TripRepository
	tx        TxManager
	metrics   Metrics
	logger    Logger
	publisher EventPublisher
}

func New(
	repo TripRepository,
	tx TxManager,
	metrics Metrics,
	logger Logger,
	publisher EventPublisher,
) *Usecase {
	return &Usecase{
		repo:      repo,
		tx:        tx,
		metrics:   metrics,
		logger:    logger,
		publisher: publisher,
	}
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

	u.publishCompleted(ctx, finished)

	return finished, nil
}

func (u *Usecase) publishCompleted(ctx context.Context, finished *model.Trip) {
	event, err := events.NewTripCompletedEvent(*finished)
	if err != nil {
		u.logger.ErrorContext(ctx, "create trip completed event failed",
			"trip_id", finished.ID.String(),
			"err", err,
		)
		return
	}

	publishCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		publishTimeout,
	)
	defer cancel()

	if err := u.publisher.PublishTripCompleted(publishCtx, event); err != nil {
		u.logger.ErrorContext(publishCtx, "publish trip completed event failed",
			"trip_id", finished.ID.String(),
			"event_id", event.EventID.String(),
			"err", err,
		)
	}
}
