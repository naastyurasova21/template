package create

import (
	"context"

	"github.com/naastyurasova21/template/internal/model"
	positioncreate "github.com/naastyurasova21/template/internal/usecase/trip/position/create"
)

type UseCase interface {
	Execute(ctx context.Context, in positioncreate.Input) (*model.TripPosition, error)
}
