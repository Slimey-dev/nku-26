-- name: CreateIngestRun :exec
INSERT INTO ingest_runs (
  id, target_term, target_session_number, status, started_at, source_root_url, parser_version
)
VALUES ($1, $2, $3, 'queued', now(), $4, $5);

-- name: MarkIngestRunRunning :exec
UPDATE ingest_runs
SET status = 'running', started_at = now(), error = NULL
WHERE id = $1;

-- name: MarkIngestRunCompleted :exec
UPDATE ingest_runs
SET status = 'completed', finished_at = now(), error = NULL
WHERE id = $1;

-- name: MarkIngestRunFailed :exec
UPDATE ingest_runs
SET status = 'failed', finished_at = now(), error = $2
WHERE id = $1;

-- name: UpsertIngestRunPage :exec
INSERT INTO ingest_run_pages (
  ingest_run_id, url, http_status, fetched_at, content_hash, encoding, content_bytes, parse_status, parse_error
)
VALUES ($1, $2, $3, now(), $4, $5, $6, $7, $8)
ON CONFLICT (ingest_run_id, url)
DO UPDATE SET
  http_status = EXCLUDED.http_status,
  fetched_at = EXCLUDED.fetched_at,
  content_hash = EXCLUDED.content_hash,
  encoding = EXCLUDED.encoding,
  content_bytes = EXCLUDED.content_bytes,
  parse_status = EXCLUDED.parse_status,
  parse_error = EXCLUDED.parse_error;

-- name: GetIngestRunByID :one
SELECT
  r.id,
  r.target_term,
  r.target_session_number,
  r.status,
  r.started_at,
  r.finished_at,
  r.source_root_url,
  r.parser_version,
  r.error,
  COALESCE(COUNT(p.id), 0)::bigint AS pages_total,
  COALESCE(SUM(CASE WHEN p.parse_status = 'failed' THEN 1 ELSE 0 END), 0)::bigint AS pages_failed
FROM ingest_runs r
LEFT JOIN ingest_run_pages p ON p.ingest_run_id = r.id
WHERE r.id = $1
GROUP BY r.id;

-- name: GetLatestIngestRunBySession :one
WITH latest AS (
  SELECT
    r.id,
    r.target_term,
    r.target_session_number,
    r.status,
    r.started_at,
    r.finished_at,
    r.source_root_url,
    r.parser_version,
    r.error
  FROM ingest_runs r
  WHERE r.target_term = $1 AND r.target_session_number = $2
  ORDER BY r.started_at DESC, r.id DESC
  LIMIT 1
)
SELECT
  r.id,
  r.target_term,
  r.target_session_number,
  r.status,
  r.started_at,
  r.finished_at,
  r.source_root_url,
  r.parser_version,
  r.error,
  COALESCE(COUNT(p.id), 0)::bigint AS pages_total,
  COALESCE(SUM(CASE WHEN p.parse_status = 'failed' THEN 1 ELSE 0 END), 0)::bigint AS pages_failed
FROM latest r
LEFT JOIN ingest_run_pages p ON p.ingest_run_id = r.id
GROUP BY
  r.id,
  r.target_term,
  r.target_session_number,
  r.status,
  r.started_at,
  r.finished_at,
  r.source_root_url,
  r.parser_version,
  r.error;

-- name: GetIngestRunEntityCounts :one
SELECT
  (SELECT COUNT(*)::bigint FROM members m WHERE m.last_seen_run_id = $1) AS members_count,
  (SELECT COUNT(*)::bigint FROM member_affiliations ma WHERE ma.last_seen_run_id = $1) AS affiliations_count,
  (SELECT COUNT(*)::bigint FROM member_seat_assignments msa WHERE msa.last_seen_run_id = $1) AS seats_count;
