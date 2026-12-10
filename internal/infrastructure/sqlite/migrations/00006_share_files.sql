-- +goose Up
-- Every file a share shares, in the order the recipient sees them. shares.file_id stays: the first of them.
CREATE TABLE share_files (
    share_id TEXT NOT NULL REFERENCES shares (id) ON DELETE CASCADE,
    file_id  TEXT NOT NULL REFERENCES files (id),
    position INTEGER NOT NULL,
    PRIMARY KEY (share_id, position)
) STRICT;

CREATE INDEX share_files_file ON share_files (file_id);

INSERT INTO share_files (share_id, file_id, position) SELECT id, file_id, 0 FROM shares;

-- +goose Down
DROP TABLE share_files;
