package inbox

import (
	"context"
	"fmt"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/db"
)

func (r *Repo) Exists(ctx context.Context, commandID uuid.UUID) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	exec := db.ExecutorFromContext(ctx, r.pool)

	query, args, err := sq.Select("1").
		From("processed_commands").
		Where(sq.Eq{"command_id": commandID}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build select command: %w", err)
	}

	var exists bool

	if err := exec.QueryRow(
		ctx,
		"SELECT EXISTS ("+query+")",
		args...,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("check processed command: %w", err)
	}

	return exists, nil
}
