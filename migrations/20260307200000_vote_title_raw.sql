-- +goose Up
ALTER TABLE votes
ADD COLUMN IF NOT EXISTS title_raw TEXT NOT NULL DEFAULT '';

UPDATE votes
SET title_raw = title
WHERE title_raw = '';

-- +goose Down
ALTER TABLE votes
DROP COLUMN IF EXISTS title_raw;
