//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

package finish

import (
	"context"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/model"
	"github.com/naastyurasova21/template/internal/model/events"
)

type (
	TripRepository interface {
		GetByID(ctx context.Context, id uuid.UUID) (*model.Trip, error)
		Update(ctx context.Context, t model.Trip) (*model.Trip, error)
	}

	TxManager interface {
		Do(ctx context.Context, fn func(ctx context.Context) error) error
	}

	Metrics interface {
		IncCompleted(ctx context.Context)
	}

	Logger interface {
		InfoContext(ctx context.Context, msg string, args ...any)
		ErrorContext(ctx context.Context, msg string, args ...any)
	}

	EventPublisher interface {
		PublishTripCompleted(
			ctx context.Context,
			event events.TripCompletedEvent,
		) error
	}
)
