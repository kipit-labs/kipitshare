-- +goose Up
-- The person's id at kipitid, which their generated avatar is drawn from, '' without one. Filled at start, once the
-- provider is known to be kipitid (People.FillAvatarIDs): here nothing says which issuer is.
ALTER TABLE users ADD COLUMN avatar_id TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN avatar_id;
