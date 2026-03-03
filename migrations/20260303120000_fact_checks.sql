-- +goose Up
CREATE TABLE IF NOT EXISTS fact_checks (
  id BIGSERIAL PRIMARY KEY,
  utterance_id BIGINT REFERENCES utterances(id) ON DELETE SET NULL,
  session_id BIGINT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
  claim_text TEXT NOT NULL,
  verdict TEXT NOT NULL CHECK (verdict IN ('true', 'false', 'misleading', 'unverifiable')),
  explanation TEXT NOT NULL,
  sources JSONB,
  model TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_fact_checks_session ON fact_checks(session_id);
CREATE INDEX IF NOT EXISTS idx_fact_checks_utterance ON fact_checks(utterance_id);

-- +goose Down
DROP TABLE IF EXISTS fact_checks;
