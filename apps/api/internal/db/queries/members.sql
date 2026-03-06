-- name: ListMembers :many
SELECT
  m.id,
  m.psp_person_id,
  m.full_name,
  m.titles_prefix,
  m.titles_suffix,
  m.electoral_region,
  m.candidate_party,
  m.profile_url
FROM members m
ORDER BY m.full_name
LIMIT $1 OFFSET $2;

-- name: ListMemberSeatsByTerm :many
SELECT
  m.id,
  m.psp_person_id,
  m.full_name,
  m.titles_prefix,
  m.titles_suffix,
  COALESCE(mtd.electoral_region, m.electoral_region) AS electoral_region,
  COALESCE(mtd.candidate_party, m.candidate_party) AS candidate_party,
  m.profile_url,
  msa.seat_number,
  COALESCE(club.affiliation_name, '') AS club_name
FROM members m
LEFT JOIN member_term_details mtd
  ON mtd.member_id = m.id AND mtd.term_number = $1
LEFT JOIN member_seat_assignments msa
  ON msa.member_id = m.id AND msa.term_number = $1
LEFT JOIN LATERAL (
  SELECT a.affiliation_name
  FROM member_affiliations a
  WHERE a.member_id = m.id
    AND a.affiliation_type = 'club'
    AND (a.valid_to IS NULL OR a.valid_to >= CURRENT_DATE)
  ORDER BY a.valid_from DESC NULLS LAST, a.id DESC
  LIMIT 1
) club ON TRUE
WHERE mtd.member_id IS NOT NULL OR msa.member_id IS NOT NULL
ORDER BY msa.seat_number ASC NULLS LAST, m.full_name ASC;

-- name: ListMembersByParty :many
SELECT
  m.id,
  m.psp_person_id,
  m.full_name,
  m.titles_prefix,
  m.titles_suffix,
  m.electoral_region,
  m.candidate_party,
  m.profile_url
FROM members m
WHERE m.candidate_party = $1
ORDER BY m.full_name
LIMIT $2 OFFSET $3;

-- name: GetMemberByID :one
SELECT
  m.id,
  m.psp_person_id,
  m.full_name,
  m.titles_prefix,
  m.titles_suffix,
  m.birth_date,
  m.electoral_region,
  m.candidate_party,
  m.profile_url
FROM members m
WHERE m.id = $1;

-- name: GetMemberAffiliations :many
SELECT
  a.affiliation_type,
  a.affiliation_name,
  a.valid_from,
  a.valid_to
FROM member_affiliations a
WHERE a.member_id = $1
ORDER BY a.valid_from DESC NULLS LAST;

-- name: GetMemberVotingRecord :many
SELECT
  v.id AS vote_id,
  v.title,
  v.voted_at,
  v.result_label,
  v.result_passed,
  vb.ballot_code,
  vb.ballot_label,
  vb.club_name_at_vote
FROM vote_ballots vb
JOIN votes v ON v.id = vb.vote_id
WHERE vb.member_id = $1
ORDER BY v.voted_at DESC NULLS LAST
LIMIT $2 OFFSET $3;
