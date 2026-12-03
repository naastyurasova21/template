
-- +goose Up
CREATE INDEX IF NOT EXISTS idx_trips_active_last_activity
ON trips (COALESCE(last_position_at, started_at), id)
WHERE status = 'active';

-- +goose Down
DROP INDEX IF EXISTS idx_trips_active_last_activity;
