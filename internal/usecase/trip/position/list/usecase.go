package list

import (
	"context"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
)

type Usecase struct {
	repo Repository
}

func New(repo Repository) *Usecase {
	return &Usecase{repo: repo}
}

func (u *Usecase) Execute(ctx context.Context, tripID uuid.UUID) ([]model.TripPosition, error) {
	return u.repo.ListPositions(ctx, tripID)
}
