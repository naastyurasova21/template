package inbox

import (
	"context"
	"fmt"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/db"
)

func (r *Repo) Save(ctx context.Context, commandID, tripID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	tx, ok := db.TxFromContext(ctx)
	if !ok {
		return fmt.Errorf("inbox save requires transaction")
	}

	query, args, err := sq.Insert("processed_commands").
		Columns("command_id", "trip_id").
		Values(commandID, tripID).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return fmt.Errorf("build insert command: %w", err)
	}

	if _, err := tx.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("save processed command: %w", err)
	}

	return nil
}
