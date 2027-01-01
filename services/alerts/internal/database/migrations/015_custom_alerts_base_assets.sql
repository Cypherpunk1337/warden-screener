-- +goose Up
ALTER TABLE custom_alerts RENAME COLUMN symbols TO base_assets;

-- +goose Down
ALTER TABLE custom_alerts RENAME COLUMN base_assets TO symbols;
