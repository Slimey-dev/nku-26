-- +goose Up
-- Add source_context JSONB to summary_sources for file:line reference tracking.
-- This allows future agents to recreate the exact chunk files and locate
-- the original source data used in summaries.
ALTER TABLE summary_sources
  ADD COLUMN source_context JSONB;

COMMENT ON COLUMN summary_sources.source_context IS
  'Optional JSON with file path, line range, chunk info. '
  'Enables file reconstruction for downstream agents (e.g. fact-checking).';

-- +goose Down
ALTER TABLE summary_sources DROP COLUMN IF EXISTS source_context;
