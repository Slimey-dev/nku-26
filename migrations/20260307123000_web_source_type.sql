-- +goose Up
-- Allow 'web' as a source_type for web-search enrichment references.
ALTER TABLE summary_sources
  DROP CONSTRAINT IF EXISTS summary_sources_source_type_check;

ALTER TABLE summary_sources
  ADD CONSTRAINT summary_sources_source_type_check
    CHECK (source_type IN ('utterance', 'vote', 'agenda_chunk', 'web'));

-- +goose Down
ALTER TABLE summary_sources
  DROP CONSTRAINT IF EXISTS summary_sources_source_type_check;

ALTER TABLE summary_sources
  ADD CONSTRAINT summary_sources_source_type_check
    CHECK (source_type IN ('utterance', 'vote', 'agenda_chunk'));
