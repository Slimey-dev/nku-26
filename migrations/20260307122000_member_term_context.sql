-- +goose Up
CREATE TABLE IF NOT EXISTS member_term_details (
  id BIGSERIAL PRIMARY KEY,
  member_id BIGINT NOT NULL REFERENCES members(id) ON DELETE CASCADE,
  term_number INTEGER NOT NULL,
  electoral_region TEXT,
  candidate_party TEXT,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id),
  UNIQUE (member_id, term_number)
);

CREATE TABLE IF NOT EXISTS member_seat_assignments (
  id BIGSERIAL PRIMARY KEY,
  member_id BIGINT NOT NULL REFERENCES members(id) ON DELETE CASCADE,
  term_number INTEGER NOT NULL,
  seat_number INTEGER NOT NULL,
  valid_from DATE,
  valid_to DATE,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id),
  UNIQUE (member_id, term_number)
);

CREATE INDEX IF NOT EXISTS idx_member_term_details_member_term ON member_term_details(member_id, term_number);
CREATE INDEX IF NOT EXISTS idx_member_seat_assignments_member_term ON member_seat_assignments(member_id, term_number);

-- +goose Down
DROP TABLE IF EXISTS member_seat_assignments;
DROP TABLE IF EXISTS member_term_details;