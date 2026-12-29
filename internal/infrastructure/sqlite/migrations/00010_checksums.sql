-- +goose Up
-- A file's SHA-256 in hex ('' until computed) and which version of the file it is of: its size, mtime and inode then.
ALTER TABLE files ADD COLUMN sha256 TEXT NOT NULL DEFAULT '';
ALTER TABLE files ADD COLUMN sha256_of TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE files DROP COLUMN sha256_of;
ALTER TABLE files DROP COLUMN sha256;
