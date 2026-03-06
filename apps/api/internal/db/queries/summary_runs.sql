-- name: CreateSummaryRun :exec
INSERT INTO summary_runs (
  id, target_term, target_session_number, mode, status, started_at
)
VALUES ($1, $2, $3, $4, 'queued', now());

-- name: GetSummaryRunByID :one
SELECT
  id, target_term, target_session_number, mode, status,
  current_stage, total_chunks, completed_chunks,
  error, started_at, finished_at
FROM summary_runs
WHERE id = $1;

-- name: MarkSummaryRunRunning :exec
UPDATE summary_runs
SET status = 'running', started_at = now(), error = NULL
WHERE id = $1;

-- name: MarkSummaryRunCompleted :exec
UPDATE summary_runs
SET status = 'completed', finished_at = now(), error = NULL
WHERE id = $1;

-- name: MarkSummaryRunFailed :exec
UPDATE summary_runs
SET status = 'failed', finished_at = now(), error = $2
WHERE id = $1;

-- name: UpdateSummaryRunStage :exec
UPDATE summary_runs
SET current_stage = $2, total_chunks = $3, completed_chunks = $4
WHERE id = $1;

-- name: IncrementSummaryRunChunks :exec
UPDATE summary_runs
SET completed_chunks = completed_chunks + 1
WHERE id = $1;
