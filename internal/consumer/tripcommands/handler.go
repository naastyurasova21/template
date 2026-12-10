package tripcommands

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model/events"
	"github.com/naastyurasova21/template/internal/usecase/trip/create"
)

type Result string

const (
	ResultCreated   Result = "created"
	ResultDuplicate Result = "duplicate"
)

type Handler struct {
	inbox   InboxRepository
	tx      TxManager
	creator TripCreator
}

func New(
	inbox InboxRepository,
	tx TxManager,
	creator TripCreator,
) *Handler {
	return &Handler{
		inbox:   inbox,
		tx:      tx,
		creator: creator,
	}
}

func (h *Handler) Handle(
	ctx context.Context,
	command events.CreateTripCommand,
) (Result, error) {
	if err := command.Validate(); err != nil {
		return "", err
	}

	var tripID uuid.UUID
	var duplicate bool

	err := h.tx.Do(ctx, func(txCtx context.Context) error {
		if err := h.inbox.Lock(txCtx, command.CommandID); err != nil {
			return fmt.Errorf("lock command: %w", err)
		}

		exists, err := h.inbox.Exists(txCtx, command.CommandID)
		if err != nil {
			return fmt.Errorf("check command: %w", err)
		}

		if exists {
			duplicate = true
			return nil
		}

		saved, err := h.creator.CreateInTransaction(txCtx, create.Input{
			UserID:   command.UserID,
			DriverID: command.DriverID,
			StartLat: *command.StartPoint.Latitude,
			StartLon: *command.StartPoint.Longitude,
			EndLat:   *command.EndPoint.Latitude,
			EndLon:   *command.EndPoint.Longitude,
			Price:    *command.Price,
		})
		if err != nil {
			return fmt.Errorf("create trip from command: %w", err)
		}

		tripID = saved.ID

		if err := h.inbox.Save(txCtx, command.CommandID, tripID); err != nil {
			return fmt.Errorf("register processed command: %w", err)
		}

		return nil
	})
	if err != nil {
		return "", err
	}

	if duplicate {
		return ResultDuplicate, nil
	}

	h.creator.RecordCreated(ctx, tripID)

	return ResultCreated, nil
}
