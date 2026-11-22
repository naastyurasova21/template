package trip

import (
	"context"
	"fmt"

	sq "github.com/Masterminds/squirrel"

	"github.com/naastyurasova21/template/internal/db"
	"github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/model"
)

func (r *Repo) Update(ctx context.Context, t model.Trip) (*model.Trip, error) {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	exec := db.ExecutorFromContext(ctx, r.pool)

	query, args, err := sq.Update("trips").
		Set("status", t.Status).
		Set("finished_at", t.FinishedAt).
		Set("updated_at", t.UpdatedAt).
		Where(sq.Eq{"id": t.ID, "status": "active"}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build update trip: %w", err)
	}

	res, err := exec.Exec(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("update trip: %w", err)
	}

	if res.RowsAffected() == 0 {
		if _, err := r.GetByID(ctx, t.ID); err != nil {
			return nil, err
		}
		return nil, trip.ErrTripCompleted
	}

	insertHistory, argsHistory, err := sq.Insert("trip_status_history").
		Columns("trip_id", "from_status", "to_status", "reason", "changed_at").
		Values(t.ID, "active", t.Status, "trip finished", t.UpdatedAt).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build insert history: %w", err)
	}

	if _, err := exec.Exec(ctx, insertHistory, argsHistory...); err != nil {
		return nil, fmt.Errorf("insert history: %w", err)
	}

	return r.GetByID(ctx, t.ID)
}
