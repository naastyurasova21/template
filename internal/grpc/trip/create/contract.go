package create

import (
	"context"

	"github.com/naastyurasova21/template/internal/model"
	createUC "github.com/naastyurasova21/template/internal/usecase/trip/create"
)

type UseCase interface {
	Execute(ctx context.Context, in createUC.Input) (*model.Trip, error)
}
