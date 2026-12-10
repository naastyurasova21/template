package inbox

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/internal/db"
)

func (r *Repo) Lock(ctx context.Context, commandID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	tx, ok := db.TxFromContext(ctx)
	if !ok {
		return fmt.Errorf("inbox lock requires transaction")
	}

	_, err := tx.Exec(
		ctx,
		"SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))",
		commandID.String(),
	)
	if err != nil {
		return fmt.Errorf("lock command: %w", err)
	}

	return nil
}
