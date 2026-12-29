-- +goose Up
-- Whether the share's creator gets an email at each finished download.
ALTER TABLE shares ADD COLUMN notify_on_download INTEGER NOT NULL DEFAULT 0 CHECK (notify_on_download IN (0, 1));

-- +goose Down
ALTER TABLE shares DROP COLUMN notify_on_download;
