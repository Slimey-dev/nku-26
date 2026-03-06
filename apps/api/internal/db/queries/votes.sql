-- name: GetVotesBySession :many
SELECT
  v.id,
  v.psp_vote_id_g,
  v.vote_number_in_session,
  v.title,
  v.voted_at,
  v.result_label,
  v.result_passed,
  v.source_vote_list_url,
  v.source_rollcall_url,
  a.agenda_number,
  a.title AS agenda_title,
  vt.present_count,
  vt.yes_count,
  vt.no_count,
  vt.abstain_count,
  vt.excused_count,
  vt.not_logged_count
FROM votes v
JOIN sessions s ON s.id = v.session_id
JOIN terms t ON t.id = s.term_id
LEFT JOIN agenda_items a ON a.id = v.agenda_item_id
LEFT JOIN vote_totals vt ON vt.vote_id = v.id
WHERE t.term_number = $1 AND s.session_number = $2
ORDER BY v.vote_number_in_session;

-- name: GetVoteDetail :one
SELECT
  v.id,
  v.psp_vote_id_g,
  v.vote_number_in_session,
  v.title,
  v.voted_at,
  v.result_label,
  v.result_passed,
  v.source_vote_list_url,
  v.source_rollcall_url,
  a.title AS agenda_title,
  vt.present_count,
  vt.needed_count,
  vt.yes_count,
  vt.no_count,
  vt.abstain_count,
  vt.excused_count,
  vt.not_logged_count
FROM votes v
LEFT JOIN agenda_items a ON a.id = v.agenda_item_id
LEFT JOIN vote_totals vt ON vt.vote_id = v.id
WHERE v.id = $1;

-- name: GetVoteBallots :many
SELECT
  vb.ballot_code,
  vb.ballot_label,
  vb.club_name_at_vote,
  m.id AS member_id,
  m.full_name AS member_name,
  m.psp_person_id AS member_psp_id
FROM vote_ballots vb
JOIN members m ON m.id = vb.member_id
WHERE vb.vote_id = $1
ORDER BY vb.club_name_at_vote, m.full_name;

-- name: GetVotePartyBreakdown :many
SELECT
  vb.club_name_at_vote AS party,
  vb.ballot_code,
  COUNT(*)::int AS count
FROM vote_ballots vb
WHERE vb.vote_id = $1
GROUP BY vb.club_name_at_vote, vb.ballot_code
ORDER BY vb.club_name_at_vote, vb.ballot_code;
