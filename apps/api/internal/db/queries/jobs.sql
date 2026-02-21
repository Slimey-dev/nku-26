-- name: CreateJob :exec
INSERT INTO jobs (id, status, source_url, claim_hint, created_at, updated_at)
VALUES ($1, 'queued', $2, $3, now(), now());

-- name: UpdateJobResult :exec
UPDATE jobs
SET status = $2,
    result_path = $3,
    error = $4,
    updated_at = now()
WHERE id = $1;

-- name: GetJobByID :one
SELECT id, status, result_path, error
FROM jobs
WHERE id = $1;

-- name: CountJobs :one
SELECT count(*)
FROM jobs;
