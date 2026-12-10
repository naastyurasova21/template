package inbox

import (
	"context"

	"github.com/google/uuid"
)

type Repository interface {
	Lock(ctx context.Context, commandID uuid.UUID) error
	Exists(ctx context.Context, commandID uuid.UUID) (bool, error)
	Save(ctx context.Context, commandID, tripID uuid.UUID) error
}
