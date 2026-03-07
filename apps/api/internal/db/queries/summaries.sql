-- name: GetNextSummaryVersion :one
SELECT COALESCE(MAX(version), 0)::int + 1 AS next_version
FROM summaries
WHERE session_id = $1 AND summary_type = $2 AND language = $3;

-- name: CreateSummary :one
INSERT INTO summaries (
  session_id, summary_type, language, version, model_name, prompt_version, content_markdown, content_json, generated_from_run_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id;

-- name: CreateSummarySource :exec
INSERT INTO summary_sources (summary_id, source_type, source_id)
VALUES ($1, $2, $3);

-- name: CreateSummarySourceWithContext :exec
INSERT INTO summary_sources (summary_id, source_type, source_id, source_context)
VALUES ($1, $2, $3, $4);

-- name: GetSummaryByID :one
SELECT
  s.id, s.session_id, s.summary_type, s.language, s.content_markdown,
  sess.session_number, t.term_number
FROM summaries s
JOIN sessions sess ON sess.id = s.session_id
JOIN terms t ON t.id = sess.term_id
WHERE s.id = $1;

-- name: GetSummaryLatestBySessionAndType :one
SELECT
  id, session_id, summary_type, language, version, model_name, prompt_version, content_markdown, content_json, generated_from_run_id, created_at
FROM summaries
WHERE session_id = $1 AND summary_type = $2 AND language = $3
ORDER BY version DESC
LIMIT 1;

-- name: GetSummaryBySessionTypeVersion :one
SELECT
  id, session_id, summary_type, language, version, model_name, prompt_version, content_markdown, content_json, generated_from_run_id, created_at
FROM summaries
WHERE session_id = $1 AND summary_type = $2 AND language = $3 AND version = $4
LIMIT 1;

-- name: GetSummarySourcesBySummaryID :many
SELECT id, summary_id, source_type, source_id, source_context
FROM summary_sources
WHERE summary_id = $1;
