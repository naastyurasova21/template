package trip

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/db"
	"github.com/naastyurasova21/template/internal/model"
)

func (r *Repo) ListPositions(ctx context.Context, tripID uuid.UUID) ([]model.TripPosition, error) {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	if _, err := r.GetByID(ctx, tripID); err != nil {
		return nil, err
	}

	exec := db.ExecutorFromContext(ctx, r.pool)

	const query = `
		SELECT id, trip_id, latitude, longitude, recorded_at, created_at
		FROM trip_positions
		WHERE trip_id = $1
		ORDER BY recorded_at ASC, id ASC
	`

	rows, err := exec.Query(ctx, query, tripID)
	if err != nil {
		return nil, fmt.Errorf("list trip positions: %w", err)
	}
	defer rows.Close()

	positions := make([]model.TripPosition, 0)

	for rows.Next() {
		var p model.TripPosition

		if err := rows.Scan(
			&p.ID,
			&p.TripID,
			&p.Latitude,
			&p.Longitude,
			&p.RecordedAt,
			&p.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan trip position: %w", err)
		}

		positions = append(positions, p)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate trip positions: %w", err)
	}

	return positions, nil
}
