package trip

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

type Repository interface {
	Save(ctx context.Context, t model.Trip) (*model.Trip, error)
	GetByID(ctx context.Context, id uuid.UUID) (*model.Trip, error)
	Finish(ctx context.Context, id uuid.UUID) (*model.Trip, error)
	Update(ctx context.Context, t model.Trip) (*model.Trip, error)
	SavePosition(ctx context.Context, p model.TripPosition) (*model.TripPosition, error)
	ListPositions(ctx context.Context, tripID uuid.UUID) ([]model.TripPosition, error)
	FindStaleTrips(ctx context.Context, staleAfter time.Duration) ([]model.StaleTrip, error)
	IsPositionStale(ctx context.Context, tripID uuid.UUID, staleAfter time.Duration) (bool, error)
}
