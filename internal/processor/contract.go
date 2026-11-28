package processor

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Repository interface {
	IsPositionStale(ctx context.Context, tripID uuid.UUID, staleAfter time.Duration) (bool, error)
}

type PushClient interface {
	RequestPosition(ctx context.Context, driverID, tripID uuid.UUID) error
}
