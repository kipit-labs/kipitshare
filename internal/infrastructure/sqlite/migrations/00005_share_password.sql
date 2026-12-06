-- +goose Up
-- The share's password itself, so its creator and the admins can see it again: '' for none, for the shares made
-- before, and once the share ended.
ALTER TABLE shares ADD COLUMN password TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE shares DROP COLUMN password;
