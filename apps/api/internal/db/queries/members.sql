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

-- name: ListOpenDataMembersByTerm :many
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
  COALESCE(club.affiliation_name, speech_party.political_party, COALESCE(mtd.candidate_party, m.candidate_party), '') AS public_party_name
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
LEFT JOIN LATERAL (
  SELECT u.political_party
  FROM utterances u
  JOIN session_days sd ON sd.id = u.session_day_id
  JOIN sessions s ON s.id = sd.session_id
  JOIN terms t ON t.id = s.term_id
  WHERE u.member_id = m.id
    AND t.term_number = $1
    AND COALESCE(u.political_party, '') <> ''
  ORDER BY u.started_at DESC NULLS LAST, u.id DESC
  LIMIT 1
) speech_party ON TRUE
WHERE mtd.member_id IS NOT NULL
   OR msa.member_id IS NOT NULL
   OR EXISTS (
     SELECT 1
     FROM utterances u
     JOIN session_days sd ON sd.id = u.session_day_id
     JOIN sessions s ON s.id = sd.session_id
     JOIN terms t ON t.id = s.term_id
     WHERE u.member_id = m.id AND t.term_number = $1
   )
ORDER BY public_party_name ASC, msa.seat_number ASC NULLS LAST, m.full_name ASC;

-- name: ListCurrentMemberOrganizationMembershipsByTerm :many
SELECT
  mom.member_id,
  COALESCE(ot.general_type_key, '') AS org_type,
  o.name_cs AS org_name
FROM member_organization_memberships mom
JOIN organizations o ON o.id = mom.organization_id
LEFT JOIN organization_types ot ON ot.id = o.organization_type_id
WHERE (o.term_number = $1 OR o.term_number IS NULL)
  AND (mom.valid_to IS NULL OR mom.valid_to >= CURRENT_DATE)
  AND (mom.valid_from IS NULL OR mom.valid_from <= CURRENT_DATE)
  AND (o.end_date IS NULL OR o.end_date >= CURRENT_DATE)
ORDER BY mom.member_id, o.priority NULLS LAST, o.name_cs;

-- name: ListCurrentMemberOrganizationFunctionsByTerm :many
SELECT
  mof.member_id,
  COALESCE(ot.general_type_key, '') AS org_type,
  o.name_cs AS org_name,
  COALESCE(ofn.general_function_key, '') AS general_function_key,
  COALESCE(ofn.function_type_name_cs, ofn.function_name_cs, '') AS function_name
FROM member_organization_functions mof
JOIN organization_functions ofn ON ofn.id = mof.organization_function_id
JOIN organizations o ON o.id = ofn.organization_id
LEFT JOIN organization_types ot ON ot.id = o.organization_type_id
WHERE (o.term_number = $1 OR o.term_number IS NULL)
  AND (mof.valid_to IS NULL OR mof.valid_to >= CURRENT_DATE)
  AND (mof.valid_from IS NULL OR mof.valid_from <= CURRENT_DATE)
  AND (o.end_date IS NULL OR o.end_date >= CURRENT_DATE)
ORDER BY mof.member_id, o.priority NULLS LAST, function_name, o.name_cs;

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
