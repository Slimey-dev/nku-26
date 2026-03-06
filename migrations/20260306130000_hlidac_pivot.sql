-- +goose Up
ALTER TABLE utterances ADD COLUMN IF NOT EXISTS hlidac_id TEXT;
ALTER TABLE utterances ADD COLUMN IF NOT EXISTS political_party TEXT;
ALTER TABLE utterances ADD COLUMN IF NOT EXISTS word_count INTEGER;
ALTER TABLE utterances ADD COLUMN IF NOT EXISTS duration_seconds INTEGER;

CREATE UNIQUE INDEX IF NOT EXISTS idx_utterances_hlidac_id ON utterances(hlidac_id) WHERE hlidac_id IS NOT NULL;

ALTER TABLE members ADD COLUMN IF NOT EXISTS hlidac_osoba_id TEXT;

-- +goose Down
ALTER TABLE members DROP COLUMN IF EXISTS hlidac_osoba_id;
DROP INDEX IF EXISTS idx_utterances_hlidac_id;
ALTER TABLE utterances DROP COLUMN IF EXISTS duration_seconds;
ALTER TABLE utterances DROP COLUMN IF EXISTS word_count;
ALTER TABLE utterances DROP COLUMN IF EXISTS political_party;
ALTER TABLE utterances DROP COLUMN IF EXISTS hlidac_id;
