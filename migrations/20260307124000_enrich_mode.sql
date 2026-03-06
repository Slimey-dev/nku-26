-- +goose Up
-- Allow 'enrich' mode for web-search enrichment of existing summaries.
ALTER TABLE summary_runs
  DROP CONSTRAINT IF EXISTS summary_runs_mode_check;

ALTER TABLE summary_runs
  ADD CONSTRAINT summary_runs_mode_check
    CHECK (mode IN ('full', 'test', 'enrich'));

-- +goose Down
ALTER TABLE summary_runs
  DROP CONSTRAINT IF EXISTS summary_runs_mode_check;

ALTER TABLE summary_runs
  ADD CONSTRAINT summary_runs_mode_check
    CHECK (mode IN ('full', 'test'));
