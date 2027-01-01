-- +goose Up
ALTER TABLE densities ALTER COLUMN id TYPE bigint;
ALTER SEQUENCE densities_id_seq AS bigint;
