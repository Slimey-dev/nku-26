-- name: UpsertTerm :one
INSERT INTO terms (term_number, label, start_date, end_date)
VALUES ($1, $2, $3, $4)
ON CONFLICT (term_number)
DO UPDATE SET
  label = EXCLUDED.label,
  start_date = EXCLUDED.start_date,
  end_date = EXCLUDED.end_date
RETURNING id;

-- name: UpsertSession :one
INSERT INTO sessions (
  term_id, session_number, status, started_at, ended_at, source_url, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (term_id, session_number)
DO UPDATE SET
  status = EXCLUDED.status,
  started_at = EXCLUDED.started_at,
  ended_at = EXCLUDED.ended_at,
  source_url = EXCLUDED.source_url,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: GetSessionByTermAndNumber :one
SELECT s.id, s.term_id, s.session_number, s.status, s.started_at, s.ended_at, s.source_url, s.last_seen_run_id
FROM sessions s
JOIN terms t ON t.id = s.term_id
WHERE t.term_number = $1 AND s.session_number = $2;

-- name: UpsertSessionDay :one
INSERT INTO session_days (
  session_id, day_date, day_order, source_url, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (session_id, day_date)
DO UPDATE SET
  day_order = EXCLUDED.day_order,
  source_url = EXCLUDED.source_url,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: UpsertAgendaItem :one
INSERT INTO agenda_items (
  session_id, agenda_number, title, is_procedural, source_anchor, source_url, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (session_id, source_anchor)
DO UPDATE SET
  agenda_number = EXCLUDED.agenda_number,
  title = EXCLUDED.title,
  is_procedural = EXCLUDED.is_procedural,
  source_url = EXCLUDED.source_url,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: UpsertDayAgendaRef :one
INSERT INTO day_agenda_refs (
  session_day_id, agenda_item_id, q_anchor, source_url, sequence_in_day, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (session_day_id, q_anchor)
DO UPDATE SET
  agenda_item_id = EXCLUDED.agenda_item_id,
  source_url = EXCLUDED.source_url,
  sequence_in_day = EXCLUDED.sequence_in_day,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: UpsertMember :one
INSERT INTO members (
  psp_person_id, full_name, titles_prefix, titles_suffix, birth_date, electoral_region, candidate_party, profile_url, hlidac_osoba_id, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (psp_person_id)
DO UPDATE SET
  full_name = EXCLUDED.full_name,
  titles_prefix = EXCLUDED.titles_prefix,
  titles_suffix = EXCLUDED.titles_suffix,
  birth_date = EXCLUDED.birth_date,
  electoral_region = EXCLUDED.electoral_region,
  candidate_party = EXCLUDED.candidate_party,
  profile_url = EXCLUDED.profile_url,
  hlidac_osoba_id = EXCLUDED.hlidac_osoba_id,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: UpsertMemberAffiliation :one
INSERT INTO member_affiliations (
  member_id, affiliation_type, affiliation_name, valid_from, valid_to, source_url, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (member_id, affiliation_type, affiliation_name, valid_from)
DO UPDATE SET
  valid_to = EXCLUDED.valid_to,
  source_url = EXCLUDED.source_url,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: UpsertMemberTermDetail :one
INSERT INTO member_term_details (
  member_id, term_number, electoral_region, candidate_party, source_url, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (member_id, term_number)
DO UPDATE SET
  electoral_region = EXCLUDED.electoral_region,
  candidate_party = EXCLUDED.candidate_party,
  source_url = EXCLUDED.source_url,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: UpsertMemberSeatAssignment :one
INSERT INTO member_seat_assignments (
  member_id, term_number, seat_number, valid_from, valid_to, source_url, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (member_id, term_number)
DO UPDATE SET
  seat_number = EXCLUDED.seat_number,
  valid_from = EXCLUDED.valid_from,
  valid_to = EXCLUDED.valid_to,
  source_url = EXCLUDED.source_url,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: UpsertUtterance :one
INSERT INTO utterances (
  session_day_id, agenda_item_id, member_id, speaker_label_raw, speaker_role_raw, utterance_seq, text_raw, text_clean, source_speech_url, source_anchor, started_at, ended_at, audio_url, video_ref, hlidac_id, political_party, word_count, duration_seconds, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
ON CONFLICT (session_day_id, source_speech_url, source_anchor)
DO UPDATE SET
  agenda_item_id = EXCLUDED.agenda_item_id,
  member_id = EXCLUDED.member_id,
  speaker_label_raw = EXCLUDED.speaker_label_raw,
  speaker_role_raw = EXCLUDED.speaker_role_raw,
  utterance_seq = EXCLUDED.utterance_seq,
  text_raw = EXCLUDED.text_raw,
  text_clean = EXCLUDED.text_clean,
  started_at = EXCLUDED.started_at,
  ended_at = EXCLUDED.ended_at,
  audio_url = EXCLUDED.audio_url,
  video_ref = EXCLUDED.video_ref,
  hlidac_id = EXCLUDED.hlidac_id,
  political_party = EXCLUDED.political_party,
  word_count = EXCLUDED.word_count,
  duration_seconds = EXCLUDED.duration_seconds,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: UpsertAgendaChunk :one
INSERT INTO agenda_chunks (
  session_day_id, agenda_item_id, chunk_seq, text_raw, text_clean, source_url, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (session_day_id, source_url)
DO UPDATE SET
  agenda_item_id = EXCLUDED.agenda_item_id,
  chunk_seq = EXCLUDED.chunk_seq,
  text_raw = EXCLUDED.text_raw,
  text_clean = EXCLUDED.text_clean,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: UpsertVote :one
INSERT INTO votes (
  psp_vote_id_g, session_id, vote_number_in_session, agenda_item_id, title, voted_at, result_label, result_passed, source_vote_list_url, source_rollcall_url, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (psp_vote_id_g)
DO UPDATE SET
  vote_number_in_session = EXCLUDED.vote_number_in_session,
  agenda_item_id = EXCLUDED.agenda_item_id,
  title = EXCLUDED.title,
  voted_at = EXCLUDED.voted_at,
  result_label = EXCLUDED.result_label,
  result_passed = EXCLUDED.result_passed,
  source_vote_list_url = EXCLUDED.source_vote_list_url,
  source_rollcall_url = EXCLUDED.source_rollcall_url,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: UpsertVoteTotals :one
INSERT INTO vote_totals (
  vote_id, present_count, needed_count, yes_count, no_count, abstain_count, excused_count, not_logged_count
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (vote_id)
DO UPDATE SET
  present_count = EXCLUDED.present_count,
  needed_count = EXCLUDED.needed_count,
  yes_count = EXCLUDED.yes_count,
  no_count = EXCLUDED.no_count,
  abstain_count = EXCLUDED.abstain_count,
  excused_count = EXCLUDED.excused_count,
  not_logged_count = EXCLUDED.not_logged_count
RETURNING id;

-- name: UpsertVoteBallot :one
INSERT INTO vote_ballots (
  vote_id, member_id, club_name_at_vote, ballot_code, ballot_label, source_url, last_seen_run_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (vote_id, member_id)
DO UPDATE SET
  club_name_at_vote = EXCLUDED.club_name_at_vote,
  ballot_code = EXCLUDED.ballot_code,
  ballot_label = EXCLUDED.ballot_label,
  source_url = EXCLUDED.source_url,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: UpsertMemberByHlidacId :one
INSERT INTO members (
  psp_person_id, full_name, titles_prefix, titles_suffix, birth_date, electoral_region, candidate_party, profile_url, hlidac_osoba_id, last_seen_run_id
)
VALUES ($1, $2, NULL, NULL, NULL, NULL, $3, '', $4, $5)
ON CONFLICT (psp_person_id)
DO UPDATE SET
  full_name = EXCLUDED.full_name,
  candidate_party = EXCLUDED.candidate_party,
  hlidac_osoba_id = EXCLUDED.hlidac_osoba_id,
  last_seen_run_id = EXCLUDED.last_seen_run_id
RETURNING id;

-- name: CountUtterancesBySession :one
SELECT COUNT(*)::bigint
FROM utterances u
JOIN session_days d ON d.id = u.session_day_id
WHERE d.session_id = $1;

-- name: CountVotesBySession :one
SELECT COUNT(*)::bigint
FROM votes
WHERE session_id = $1;

-- name: DeleteStaleUtterances :exec
DELETE FROM utterances
WHERE session_day_id = $1 AND last_seen_run_id <> $2;

-- name: DeleteStaleAgendaChunks :exec
DELETE FROM agenda_chunks
WHERE session_day_id = $1 AND last_seen_run_id <> $2;

-- name: TopSpeakersBySession :many
SELECT
  COALESCE(m.full_name, u.speaker_label_raw, 'Neznámý řečník') AS speaker,
  COUNT(*)::bigint AS utterance_count
FROM utterances u
LEFT JOIN members m ON m.id = u.member_id
JOIN session_days d ON d.id = u.session_day_id
WHERE d.session_id = $1
GROUP BY COALESCE(m.full_name, u.speaker_label_raw, 'Neznámý řečník')
ORDER BY utterance_count DESC
LIMIT $2;
