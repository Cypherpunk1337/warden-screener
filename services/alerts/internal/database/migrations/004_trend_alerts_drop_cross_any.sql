-- +goose Up
UPDATE trend_alerts SET direction = 'cross_up' WHERE direction = 'cross_any';
ALTER TABLE trend_alerts DROP CONSTRAINT IF EXISTS trend_alerts_direction_check;
ALTER TABLE trend_alerts ADD CONSTRAINT trend_alerts_direction_check
    CHECK (direction IN ('cross_up', 'cross_down'));

-- +goose Down
ALTER TABLE trend_alerts DROP CONSTRAINT IF EXISTS trend_alerts_direction_check;
ALTER TABLE trend_alerts ADD CONSTRAINT trend_alerts_direction_check
    CHECK (direction IN ('cross_up', 'cross_down', 'cross_any'));
