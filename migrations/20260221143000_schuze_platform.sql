-- +goose Up
CREATE TABLE IF NOT EXISTS ingest_runs (
  id TEXT PRIMARY KEY,
  target_term INTEGER NOT NULL,
  target_session_number INTEGER NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'completed', 'failed')),
  started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at TIMESTAMPTZ,
  source_root_url TEXT NOT NULL,
  parser_version TEXT NOT NULL,
  error TEXT
);

CREATE TABLE IF NOT EXISTS ingest_run_pages (
  id BIGSERIAL PRIMARY KEY,
  ingest_run_id TEXT NOT NULL REFERENCES ingest_runs(id) ON DELETE CASCADE,
  url TEXT NOT NULL,
  http_status INTEGER NOT NULL,
  fetched_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  content_hash TEXT,
  encoding TEXT,
  content_bytes INTEGER,
  parse_status TEXT NOT NULL CHECK (parse_status IN ('ok', 'failed')),
  parse_error TEXT,
  UNIQUE (ingest_run_id, url)
);

CREATE TABLE IF NOT EXISTS terms (
  id BIGSERIAL PRIMARY KEY,
  term_number INTEGER NOT NULL UNIQUE,
  label TEXT NOT NULL,
  start_date DATE,
  end_date DATE
);

CREATE TABLE IF NOT EXISTS sessions (
  id BIGSERIAL PRIMARY KEY,
  term_id BIGINT NOT NULL REFERENCES terms(id),
  session_number INTEGER NOT NULL,
  status TEXT,
  started_at TIMESTAMPTZ,
  ended_at TIMESTAMPTZ,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id),
  UNIQUE (term_id, session_number)
);

CREATE TABLE IF NOT EXISTS session_days (
  id BIGSERIAL PRIMARY KEY,
  session_id BIGINT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
  day_date DATE NOT NULL,
  day_order INTEGER NOT NULL,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id),
  UNIQUE (session_id, day_date)
);

CREATE TABLE IF NOT EXISTS agenda_items (
  id BIGSERIAL PRIMARY KEY,
  session_id BIGINT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
  agenda_number INTEGER,
  title TEXT NOT NULL,
  is_procedural BOOLEAN NOT NULL DEFAULT FALSE,
  source_anchor TEXT,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id),
  UNIQUE (session_id, source_anchor)
);

CREATE TABLE IF NOT EXISTS day_agenda_refs (
  id BIGSERIAL PRIMARY KEY,
  session_day_id BIGINT NOT NULL REFERENCES session_days(id) ON DELETE CASCADE,
  agenda_item_id BIGINT REFERENCES agenda_items(id) ON DELETE SET NULL,
  q_anchor TEXT NOT NULL,
  source_url TEXT NOT NULL,
  sequence_in_day INTEGER NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id),
  UNIQUE (session_day_id, q_anchor)
);

CREATE TABLE IF NOT EXISTS members (
  id BIGSERIAL PRIMARY KEY,
  psp_person_id INTEGER NOT NULL UNIQUE,
  full_name TEXT NOT NULL,
  titles_prefix TEXT,
  titles_suffix TEXT,
  birth_date DATE,
  electoral_region TEXT,
  candidate_party TEXT,
  profile_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id)
);

CREATE TABLE IF NOT EXISTS member_affiliations (
  id BIGSERIAL PRIMARY KEY,
  member_id BIGINT NOT NULL REFERENCES members(id) ON DELETE CASCADE,
  affiliation_type TEXT NOT NULL CHECK (affiliation_type IN ('club', 'candidate_party')),
  affiliation_name TEXT NOT NULL,
  valid_from DATE,
  valid_to DATE,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id),
  UNIQUE (member_id, affiliation_type, affiliation_name, valid_from)
);

CREATE TABLE IF NOT EXISTS utterances (
  id BIGSERIAL PRIMARY KEY,
  session_day_id BIGINT NOT NULL REFERENCES session_days(id) ON DELETE CASCADE,
  agenda_item_id BIGINT REFERENCES agenda_items(id) ON DELETE SET NULL,
  member_id BIGINT REFERENCES members(id) ON DELETE SET NULL,
  speaker_label_raw TEXT,
  speaker_role_raw TEXT,
  utterance_seq INTEGER NOT NULL,
  text_raw TEXT NOT NULL,
  text_clean TEXT NOT NULL,
  source_speech_url TEXT NOT NULL,
  source_anchor TEXT,
  started_at TIMESTAMPTZ,
  ended_at TIMESTAMPTZ,
  audio_url TEXT,
  video_ref TEXT,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id),
  UNIQUE (session_day_id, source_speech_url, source_anchor)
);

CREATE TABLE IF NOT EXISTS agenda_chunks (
  id BIGSERIAL PRIMARY KEY,
  session_day_id BIGINT NOT NULL REFERENCES session_days(id) ON DELETE CASCADE,
  agenda_item_id BIGINT REFERENCES agenda_items(id) ON DELETE SET NULL,
  chunk_seq INTEGER NOT NULL,
  text_raw TEXT NOT NULL,
  text_clean TEXT NOT NULL,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id),
  UNIQUE (session_day_id, source_url)
);

CREATE TABLE IF NOT EXISTS votes (
  id BIGSERIAL PRIMARY KEY,
  psp_vote_id_g INTEGER NOT NULL UNIQUE,
  session_id BIGINT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
  vote_number_in_session INTEGER NOT NULL,
  agenda_item_id BIGINT REFERENCES agenda_items(id) ON DELETE SET NULL,
  title TEXT NOT NULL,
  voted_at TIMESTAMPTZ,
  result_label TEXT NOT NULL,
  result_passed BOOLEAN NOT NULL DEFAULT FALSE,
  source_vote_list_url TEXT NOT NULL,
  source_rollcall_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id)
);

CREATE TABLE IF NOT EXISTS vote_totals (
  id BIGSERIAL PRIMARY KEY,
  vote_id BIGINT NOT NULL REFERENCES votes(id) ON DELETE CASCADE UNIQUE,
  present_count INTEGER,
  needed_count INTEGER,
  yes_count INTEGER,
  no_count INTEGER,
  abstain_count INTEGER,
  excused_count INTEGER,
  not_logged_count INTEGER
);

CREATE TABLE IF NOT EXISTS vote_ballots (
  id BIGSERIAL PRIMARY KEY,
  vote_id BIGINT NOT NULL REFERENCES votes(id) ON DELETE CASCADE,
  member_id BIGINT NOT NULL REFERENCES members(id) ON DELETE CASCADE,
  club_name_at_vote TEXT,
  ballot_code TEXT NOT NULL CHECK (ballot_code IN ('A', 'N', 'Z', 'M', '0')),
  ballot_label TEXT NOT NULL,
  source_url TEXT NOT NULL,
  last_seen_run_id TEXT NOT NULL REFERENCES ingest_runs(id),
  UNIQUE (vote_id, member_id)
);

CREATE TABLE IF NOT EXISTS summaries (
  id BIGSERIAL PRIMARY KEY,
  session_id BIGINT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
  summary_type TEXT NOT NULL CHECK (summary_type IN ('session', 'day', 'agenda', 'speaker', 'vote_overview')),
  language TEXT NOT NULL CHECK (language IN ('cs')),
  version INTEGER NOT NULL,
  model_name TEXT NOT NULL,
  prompt_version TEXT NOT NULL,
  content_markdown TEXT NOT NULL,
  content_json JSONB,
  generated_from_run_id TEXT NOT NULL REFERENCES ingest_runs(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (session_id, summary_type, language, version)
);

CREATE TABLE IF NOT EXISTS summary_sources (
  id BIGSERIAL PRIMARY KEY,
  summary_id BIGINT NOT NULL REFERENCES summaries(id) ON DELETE CASCADE,
  source_type TEXT NOT NULL CHECK (source_type IN ('utterance', 'vote', 'agenda_chunk')),
  source_id BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_ingest_run_pages_run ON ingest_run_pages(ingest_run_id);
CREATE INDEX IF NOT EXISTS idx_sessions_term_number ON sessions(term_id, session_number);
CREATE INDEX IF NOT EXISTS idx_session_days_session ON session_days(session_id);
CREATE INDEX IF NOT EXISTS idx_agenda_items_session ON agenda_items(session_id);
CREATE INDEX IF NOT EXISTS idx_utterances_session_day ON utterances(session_day_id, utterance_seq);
CREATE INDEX IF NOT EXISTS idx_votes_session ON votes(session_id, vote_number_in_session);
CREATE INDEX IF NOT EXISTS idx_vote_ballots_vote ON vote_ballots(vote_id);
CREATE INDEX IF NOT EXISTS idx_summaries_session_type ON summaries(session_id, summary_type, language, version DESC);

-- +goose Down
DROP TABLE IF EXISTS summary_sources;
DROP TABLE IF EXISTS summaries;
DROP TABLE IF EXISTS vote_ballots;
DROP TABLE IF EXISTS vote_totals;
DROP TABLE IF EXISTS votes;
DROP TABLE IF EXISTS agenda_chunks;
DROP TABLE IF EXISTS utterances;
DROP TABLE IF EXISTS member_affiliations;
DROP TABLE IF EXISTS members;
DROP TABLE IF EXISTS day_agenda_refs;
DROP TABLE IF EXISTS agenda_items;
DROP TABLE IF EXISTS session_days;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS terms;
DROP TABLE IF EXISTS ingest_run_pages;
DROP TABLE IF EXISTS ingest_runs;
