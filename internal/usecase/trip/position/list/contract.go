package list

import (
	"context"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

type Repository interface {
	ListPositions(ctx context.Context, tripID uuid.UUID) ([]model.TripPosition, error)
}
