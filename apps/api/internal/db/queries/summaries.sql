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
