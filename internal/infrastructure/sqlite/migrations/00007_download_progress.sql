-- +goose Up
-- What each download session received of each file of its share, so a download counts once the session holds all of
-- the file, whatever order its requests came in; and the numbers the Shares page recaps.
CREATE TABLE download_progress (
    session_id TEXT NOT NULL REFERENCES download_sessions (id) ON DELETE CASCADE,
    position   INTEGER NOT NULL, -- the file in its share, -1 for the archive of all of them
    ranges     TEXT NOT NULL,    -- the bytes received, merged: "0-100,200-300", ends excluded
    done_at    TEXT,             -- when the session held all of it
    PRIMARY KEY (session_id, position)
) STRICT;

-- Whole downloads of each file of a share.
ALTER TABLE share_files ADD COLUMN downloads INTEGER NOT NULL DEFAULT 0;
-- Download sessions opened, bytes sent, how long its sessions were sending, and when it last sent.
ALTER TABLE shares ADD COLUMN visits INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shares ADD COLUMN bytes_sent INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shares ADD COLUMN sending_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shares ADD COLUMN last_sent_at TEXT;

-- What the past can tell: a share of one file was downloaded as often as its file; the sessions still kept were visits.
UPDATE share_files SET downloads = (SELECT s.downloads FROM shares AS s WHERE s.id = share_files.share_id)
WHERE (SELECT count(*) FROM share_files AS o WHERE o.share_id = share_files.share_id) = 1;
UPDATE shares SET visits = max(downloads, (SELECT count(*) FROM download_sessions AS d WHERE d.share_id = shares.id));

-- +goose Down
ALTER TABLE shares DROP COLUMN last_sent_at;
ALTER TABLE shares DROP COLUMN sending_ms;
ALTER TABLE shares DROP COLUMN bytes_sent;
ALTER TABLE shares DROP COLUMN visits;
ALTER TABLE share_files DROP COLUMN downloads;
DROP TABLE download_progress;
