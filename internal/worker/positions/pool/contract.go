//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=worker

package worker

import (
	"context"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

type Queue interface {
	Take(ctx context.Context) (model.StaleTrip, error)
	Done(tripID uuid.UUID)
}

type Processor interface {
	Process(ctx context.Context, trip model.StaleTrip) error
}
