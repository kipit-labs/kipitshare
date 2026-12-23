-- +goose Up
-- The version of the picture kipitid has of them, '' without one.
ALTER TABLE users ADD COLUMN picture TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN picture;
