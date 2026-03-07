-- +goose Up
CREATE TABLE IF NOT EXISTS hlidac_speaker_stubs (
  id BIGSERIAL PRIMARY KEY,
  hlidac_osoba_id TEXT NOT NULL UNIQUE,
  full_name TEXT NOT NULL,
  political_party TEXT,
  canonical_member_id BIGINT REFERENCES members(id) ON DELETE SET NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id)
);

ALTER TABLE utterances
ADD COLUMN IF NOT EXISTS speaker_stub_id BIGINT REFERENCES hlidac_speaker_stubs(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_hlidac_speaker_stubs_member ON hlidac_speaker_stubs(canonical_member_id);
CREATE INDEX IF NOT EXISTS idx_utterances_speaker_stub ON utterances(speaker_stub_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_members_hlidac_osoba_id
  ON members(hlidac_osoba_id)
  WHERE hlidac_osoba_id IS NOT NULL AND hlidac_osoba_id <> '' AND psp_person_id > 0;

INSERT INTO hlidac_speaker_stubs (hlidac_osoba_id, full_name, political_party, last_seen_run_id)
SELECT DISTINCT ON (m.hlidac_osoba_id)
  m.hlidac_osoba_id,
  m.full_name,
  m.candidate_party,
  m.last_seen_run_id
FROM members m
WHERE m.psp_person_id < 0
  AND m.hlidac_osoba_id IS NOT NULL
  AND m.hlidac_osoba_id <> ''
ON CONFLICT (hlidac_osoba_id) DO UPDATE SET
  full_name = EXCLUDED.full_name,
  political_party = EXCLUDED.political_party,
  last_seen_run_id = EXCLUDED.last_seen_run_id;

WITH unique_real_members AS (
  SELECT MIN(id) AS member_id, full_name
  FROM members
  WHERE psp_person_id > 0
  GROUP BY full_name
  HAVING COUNT(*) = 1
)
UPDATE hlidac_speaker_stubs hs
SET canonical_member_id = urm.member_id
FROM unique_real_members urm
WHERE hs.full_name = urm.full_name
  AND hs.canonical_member_id IS NULL;

UPDATE members m
SET hlidac_osoba_id = hs.hlidac_osoba_id
FROM hlidac_speaker_stubs hs
WHERE hs.canonical_member_id = m.id
  AND (m.hlidac_osoba_id IS NULL OR m.hlidac_osoba_id = '');

UPDATE utterances u
SET
  speaker_stub_id = hs.id,
  member_id = hs.canonical_member_id
FROM members m
JOIN hlidac_speaker_stubs hs ON hs.hlidac_osoba_id = m.hlidac_osoba_id
WHERE u.member_id = m.id
  AND m.psp_person_id < 0;

DELETE FROM members
WHERE psp_person_id < 0;

-- +goose Down
DROP INDEX IF EXISTS idx_members_hlidac_osoba_id;
DROP INDEX IF EXISTS idx_utterances_speaker_stub;
DROP INDEX IF EXISTS idx_hlidac_speaker_stubs_member;
ALTER TABLE utterances DROP COLUMN IF EXISTS speaker_stub_id;
DROP TABLE IF EXISTS hlidac_speaker_stubs;
