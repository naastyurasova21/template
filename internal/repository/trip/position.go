package trip

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/naastyurasova21/template/internal/db"
	domaintrip "github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/model"
)

func (r *Repo) SavePosition(ctx context.Context, p model.TripPosition) (*model.TripPosition, error) {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	exec := db.ExecutorFromContext(ctx, r.pool)

	const updateTrip = `
		UPDATE trips
		SET last_position_at = GREATEST(
			COALESCE(last_position_at, $1),
			$1
		)
		WHERE id = $2 AND status = 'active'
		RETURNING id
	`

	var tripID string
	err := exec.QueryRow(ctx, updateTrip, p.RecordedAt, p.TripID).Scan(&tripID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if _, getErr := r.GetByID(ctx, p.TripID); getErr != nil {
				return nil, getErr
			}
			return nil, domaintrip.ErrTripCompleted
		}
		return nil, fmt.Errorf("update trip last position: %w", err)
	}

	const insertPosition = `
		INSERT INTO trip_positions (
			trip_id, latitude, longitude, recorded_at
		)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at
	`

	err = exec.QueryRow(
		ctx,
		insertPosition,
		p.TripID,
		p.Latitude,
		p.Longitude,
		p.RecordedAt,
	).Scan(&p.ID, &p.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert trip position: %w", err)
	}

	return &p, nil
}
