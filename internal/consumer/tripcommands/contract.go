//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

package tripcommands

import (
	"context"

	"github.com/google/uuid"
	kafkago "github.com/segmentio/kafka-go"

	"github.com/naastyurasova21/template/internal/model"
	"github.com/naastyurasova21/template/internal/model/events"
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

type CommandHandler interface {
	Handle(ctx context.Context, command events.CreateTripCommand) (Result, error)
}

type DeadLetterPublisher interface {
	Publish(ctx context.Context, original kafkago.Message, reason string, cause error) error
}

type MessageLogger interface {
	InfoContext(ctx context.Context, msg string, args ...any)
	ErrorContext(ctx context.Context, msg string, args ...any)
}

type CommandMetrics interface {
	IncCommandsConsumed(ctx context.Context, result string)
}
