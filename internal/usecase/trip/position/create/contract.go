package create

import (
	"context"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

type TripRepository interface {
	SavePosition(ctx context.Context, p model.TripPosition) (*model.TripPosition, error)
}

type TxManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type PositionQueue interface {
	Cancel(tripID uuid.UUID) bool
}
type PositionMetrics interface {
	IncPositionSaved(ctx context.Context)
	IncPositionRequest(ctx context.Context, result string)
}
