//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

package tripcommands

import (
	"context"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
	"github.com/naastyurasova21/template/internal/usecase/trip/create"
)

type InboxRepository interface {
	Lock(ctx context.Context, commandID uuid.UUID) error
	Exists(ctx context.Context, commandID uuid.UUID) (bool, error)
	Save(ctx context.Context, commandID, tripID uuid.UUID) error
}

type TxManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type TripCreator interface {
	CreateInTransaction(ctx context.Context, in create.Input) (*model.Trip, error)
	RecordCreated(ctx context.Context, tripID uuid.UUID)
}
