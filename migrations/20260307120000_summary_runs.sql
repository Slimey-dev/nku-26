-- +goose Up

CREATE TABLE IF NOT EXISTS summary_runs (
  id TEXT PRIMARY KEY,
  target_term INTEGER NOT NULL,
  target_session_number INTEGER NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('full', 'test')),
  status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'completed', 'failed')),
  current_stage TEXT,
  total_chunks INTEGER,
  completed_chunks INTEGER NOT NULL DEFAULT 0,
  error TEXT,
  started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at TIMESTAMPTZ
);

-- Drop the FK constraint on summaries.generated_from_run_id so it can
-- reference either an ingest_run or a summary_run.
ALTER TABLE summaries
  DROP CONSTRAINT IF EXISTS summaries_generated_from_run_id_fkey;

-- +goose Down

ALTER TABLE summaries
  ADD CONSTRAINT summaries_generated_from_run_id_fkey
    FOREIGN KEY (generated_from_run_id) REFERENCES ingest_runs(id);

DROP TABLE IF EXISTS summary_runs;
