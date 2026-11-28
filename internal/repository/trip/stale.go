package trip

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/naastyurasova21/template/internal/db"
	"github.com/naastyurasova21/template/internal/model"
)

func (r *Repo) FindStaleTrips(ctx context.Context, staleAfter time.Duration) ([]model.StaleTrip, error) {
	if staleAfter <= 0 {
		return nil, errors.New("staleAfter must be positive")
	}

	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	exec := db.ExecutorFromContext(ctx, r.pool)

	const query = `
		SELECT
			id,
			driver_id,
			COALESCE(last_position_at, started_at) AS last_activity
		FROM trips
		WHERE status = 'active'
		  AND COALESCE(last_position_at, started_at) <
		      NOW() - ($1::bigint * INTERVAL '1 microsecond')
		ORDER BY last_activity ASC, id ASC
	`

	rows, err := exec.Query(ctx, query, staleAfter.Microseconds())
	if err != nil {
		return nil, fmt.Errorf("find stale trips: %w", err)
	}
	defer rows.Close()

	trips := make([]model.StaleTrip, 0)

	for rows.Next() {
		var trip model.StaleTrip

		if err := rows.Scan(
			&trip.TripID,
			&trip.DriverID,
			&trip.LastActivity,
		); err != nil {
			return nil, fmt.Errorf("scan stale trip: %w", err)
		}

		trips = append(trips, trip)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate stale trips: %w", err)
	}

	return trips, nil
}
