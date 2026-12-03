package trip

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/naastyurasova21/template/internal/db"
)

func (r *Repo) IsPositionStale(
	ctx context.Context,
	tripID uuid.UUID,
	staleAfter time.Duration,
) (bool, error) {
	if staleAfter <= 0 {
		return false, errors.New("staleAfter must be positive")
	}

	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	exec := db.ExecutorFromContext(ctx, r.pool)

	const query = `
		SELECT
			status = 'active'
			AND COALESCE(last_position_at, started_at) <
				NOW() - ($2::bigint * INTERVAL '1 microsecond')
		FROM trips
		WHERE id = $1
	`

	var stale bool

	err := exec.QueryRow(ctx, query, tripID, staleAfter.Microseconds()).Scan(&stale)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}

		return false, fmt.Errorf("check stale trip position: %w", err)
	}

	return stale, nil
}
