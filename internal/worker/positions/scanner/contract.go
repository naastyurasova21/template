//go:generate go tool mockgen -source contract.go -destination mocks_test.go -package scanner

package scanner

import (
	"context"
	"time"

	"github.com/naastyurasova21/template/internal/model"
)

type Repository interface {
	FindStaleTrips(ctx context.Context, staleAfter time.Duration) ([]model.StaleTrip, error)
}

type SubmitFunc func(context.Context, model.StaleTrip)
