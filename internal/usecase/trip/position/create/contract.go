package create

import (
	"context"

	"github.com/naastyurasova21/template/internal/model"
)

type TripRepository interface {
	SavePosition(ctx context.Context, p model.TripPosition) (*model.TripPosition, error)
}

type TxManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}
