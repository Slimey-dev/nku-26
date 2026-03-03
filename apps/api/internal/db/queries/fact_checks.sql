-- name: CreateFactCheck :one
INSERT INTO fact_checks (
  utterance_id, session_id, claim_text, verdict, explanation, sources, model
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: GetFactChecksBySession :many
SELECT
  fc.id,
  fc.utterance_id,
  fc.claim_text,
  fc.verdict,
  fc.explanation,
  fc.sources,
  fc.model,
  fc.created_at,
  m.full_name AS speaker_name
FROM fact_checks fc
LEFT JOIN utterances u ON u.id = fc.utterance_id
LEFT JOIN members m ON m.id = u.member_id
WHERE fc.session_id = (
  SELECT s.id FROM sessions s JOIN terms t ON t.id = s.term_id
  WHERE t.term_number = $1 AND s.session_number = $2
)
ORDER BY fc.created_at DESC
LIMIT $3 OFFSET $4;

-- name: GetFactChecksByUtterance :many
SELECT
  fc.id,
  fc.claim_text,
  fc.verdict,
  fc.explanation,
  fc.sources,
  fc.model,
  fc.created_at
FROM fact_checks fc
WHERE fc.utterance_id = $1
ORDER BY fc.created_at DESC;
