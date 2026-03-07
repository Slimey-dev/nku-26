-- name: ListSessions :many
SELECT
  s.id,
  s.term_id,
  t.term_number,
  s.session_number,
  s.status,
  s.started_at,
  s.ended_at,
  s.source_url
FROM sessions s
JOIN terms t ON t.id = s.term_id
ORDER BY t.term_number DESC, s.session_number DESC
LIMIT $1 OFFSET $2;

-- name: GetSessionDays :many
SELECT
  d.id,
  d.day_date,
  d.day_order,
  d.source_url
FROM session_days d
JOIN sessions s ON s.id = d.session_id
JOIN terms t ON t.id = s.term_id
WHERE t.term_number = $1 AND s.session_number = $2
ORDER BY d.day_order;

-- name: GetSessionAgendaItems :many
SELECT
  a.id,
  a.agenda_number,
  a.title,
  a.is_procedural,
  a.source_url
FROM agenda_items a
JOIN sessions s ON s.id = a.session_id
JOIN terms t ON t.id = s.term_id
WHERE t.term_number = $1 AND s.session_number = $2
ORDER BY a.agenda_number NULLS LAST;

-- name: GetUtterancesBySession :many
SELECT
  u.id,
  u.utterance_seq,
  u.text_clean,
  u.source_speech_url,
  COALESCE(u.speaker_label_raw, m.full_name, hs.full_name) AS speaker_label_raw,
  u.speaker_role_raw,
  COALESCE(m.full_name, hs.full_name, u.speaker_label_raw) AS member_name,
  m.psp_person_id AS member_psp_id,
  COALESCE(u.political_party, m.candidate_party, hs.political_party) AS political_party,
  a.title AS agenda_title,
  d.day_order
FROM utterances u
JOIN session_days d ON d.id = u.session_day_id
LEFT JOIN members m ON m.id = u.member_id
LEFT JOIN hlidac_speaker_stubs hs ON hs.id = u.speaker_stub_id
LEFT JOIN agenda_items a ON a.id = u.agenda_item_id
WHERE d.session_id = (
  SELECT s.id FROM sessions s JOIN terms t ON t.id = s.term_id
  WHERE t.term_number = $1 AND s.session_number = $2
)
ORDER BY d.day_order, u.utterance_seq
LIMIT $3 OFFSET $4;

-- name: GetAllUtterancesForSession :many
SELECT
  u.id,
  u.utterance_seq,
  u.text_clean,
  u.source_speech_url,
  COALESCE(u.speaker_label_raw, m.full_name, hs.full_name) AS speaker_label_raw,
  u.started_at,
  u.duration_seconds,
  u.session_day_id,
  u.agenda_item_id,
  u.member_id,
  COALESCE(m.full_name, hs.full_name, u.speaker_label_raw) AS member_name,
  COALESCE(u.political_party, m.candidate_party, hs.political_party) AS member_party,
  a.agenda_number,
  a.title AS agenda_title,
  d.day_order,
  d.day_date
FROM utterances u
JOIN session_days d ON d.id = u.session_day_id
LEFT JOIN members m ON m.id = u.member_id
LEFT JOIN hlidac_speaker_stubs hs ON hs.id = u.speaker_stub_id
LEFT JOIN agenda_items a ON a.id = u.agenda_item_id
WHERE d.session_id = (
  SELECT s.id FROM sessions s JOIN terms t ON t.id = s.term_id
  WHERE t.term_number = $1 AND s.session_number = $2
)
ORDER BY d.day_order, u.utterance_seq;
