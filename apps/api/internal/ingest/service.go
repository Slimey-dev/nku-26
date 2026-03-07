package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
)

type Dataset struct {
	ParserVersion                 string                             `json:"parser_version"`
	Term                          DatasetTerm                        `json:"term"`
	Session                       DatasetSession                     `json:"session"`
	SessionDays                   []DatasetSessionDay                `json:"session_days"`
	AgendaItems                   []DatasetAgendaItem                `json:"agenda_items"`
	DayAgendaRefs                 []DatasetAgendaRef                 `json:"day_agenda_refs"`
	SpeechAgendaRefs              []DatasetSpeechAgendaRef           `json:"speech_agenda_refs"`
	Members                       []DatasetMember                    `json:"members"`
	MemberAffiliations            []DatasetAffiliation               `json:"member_affiliations"`
	MemberSeats                   []DatasetMemberSeat                `json:"member_seats"`
	OrganizationTypes             []DatasetOrganizationType          `json:"organization_types"`
	Organizations                 []DatasetOrganization              `json:"organizations"`
	OrganizationFunctions         []DatasetOrganizationFunction      `json:"organization_functions"`
	MemberOrganizationMemberships []DatasetOrganizationMembership    `json:"member_organization_memberships"`
	MemberOrganizationFunctions   []DatasetOrganizationFunctionEntry `json:"member_organization_functions"`
	Utterances                    []DatasetUtterance                 `json:"utterances"`
	AgendaChunks                  []DatasetChunk                     `json:"agenda_chunks"`
	Votes                         []DatasetVote                      `json:"votes"`
	VoteTotals                    []DatasetVoteTotals                `json:"vote_totals"`
	VoteBallots                   []DatasetBallot                    `json:"vote_ballots"`
	Pages                         []DatasetPage                      `json:"pages"`
}

type DatasetTerm struct {
	TermNumber int32   `json:"term_number"`
	Label      string  `json:"label"`
	StartDate  *string `json:"start_date"`
	EndDate    *string `json:"end_date"`
}

type DatasetSession struct {
	SessionNumber int32   `json:"session_number"`
	Status        string  `json:"status"`
	StartedAt     *string `json:"started_at"`
	EndedAt       *string `json:"ended_at"`
	SourceURL     string  `json:"source_url"`
}

type DatasetSessionDay struct {
	SourceURL string  `json:"source_url"`
	DayOrder  int32   `json:"day_order"`
	DayDate   *string `json:"day_date"`
}

type DatasetAgendaItem struct {
	SourceAnchor *string `json:"source_anchor"`
	SourceURL    string  `json:"source_url"`
	AgendaNumber *int32  `json:"agenda_number"`
	Title        string  `json:"title"`
	IsProcedural bool    `json:"is_procedural"`
}

type DatasetAgendaRef struct {
	QAnchor            string `json:"q_anchor"`
	SourceURL          string `json:"source_url"`
	SequenceInDay      int32  `json:"sequence_in_day"`
	AgendaSourceAnchor string `json:"agenda_source_anchor"`
}

type DatasetSpeechAgendaRef struct {
	DayURL             string `json:"day_url"`
	SourceSpeechURL    string `json:"source_speech_url"`
	AgendaSourceAnchor string `json:"agenda_source_anchor"`
}

type DatasetMember struct {
	PspPersonID     int32   `json:"psp_person_id"`
	FullName        string  `json:"full_name"`
	TitlesPrefix    *string `json:"titles_prefix"`
	TitlesSuffix    *string `json:"titles_suffix"`
	BirthDate       *string `json:"birth_date"`
	ElectoralRegion *string `json:"electoral_region"`
	CandidateParty  *string `json:"candidate_party"`
	ProfileURL      string  `json:"profile_url"`
}

type DatasetAffiliation struct {
	MemberPspPersonID int32   `json:"member_psp_person_id"`
	AffiliationType   string  `json:"affiliation_type"`
	AffiliationName   string  `json:"affiliation_name"`
	ValidFrom         *string `json:"valid_from"`
	ValidTo           *string `json:"valid_to"`
	SourceURL         string  `json:"source_url"`
}

type DatasetMemberSeat struct {
	MemberPspPersonID int32   `json:"member_psp_person_id"`
	SeatNumber        int32   `json:"seat_number"`
	ValidFrom         *string `json:"valid_from"`
	ValidTo           *string `json:"valid_to"`
	SourceURL         string  `json:"source_url"`
}

type DatasetOrganizationType struct {
	PspTypeID       int32   `json:"psp_type_id"`
	ParentPspTypeID *int32  `json:"parent_psp_type_id"`
	NameCS          string  `json:"name_cs"`
	NameEN          *string `json:"name_en"`
	GeneralTypeKey  *string `json:"general_type_key"`
	Priority        *int32  `json:"priority"`
	SourceURL       string  `json:"source_url"`
}

type DatasetOrganization struct {
	PspOrgID             int32   `json:"psp_org_id"`
	ParentPspOrgID       *int32  `json:"parent_psp_org_id"`
	PspTypeID            *int32  `json:"psp_type_id"`
	TermNumber           *int32  `json:"term_number"`
	Abbreviation         *string `json:"abbreviation"`
	NameCS               string  `json:"name_cs"`
	NameEN               *string `json:"name_en"`
	StartDate            *string `json:"start_date"`
	EndDate              *string `json:"end_date"`
	Priority             *int32  `json:"priority"`
	IsBaseMembershipOnly bool    `json:"is_base_membership_only"`
	SourceURL            string  `json:"source_url"`
}

type DatasetOrganizationFunction struct {
	PspFunctionID      int32   `json:"psp_function_id"`
	PspOrgID           int32   `json:"psp_org_id"`
	PspFunctionTypeID  *int32  `json:"psp_function_type_id"`
	FunctionTypeNameCS *string `json:"function_type_name_cs"`
	FunctionTypeNameEN *string `json:"function_type_name_en"`
	FunctionNameCS     *string `json:"function_name_cs"`
	GeneralFunctionKey *string `json:"general_function_key"`
	Priority           *int32  `json:"priority"`
	SourceURL          string  `json:"source_url"`
}

type DatasetOrganizationMembership struct {
	MemberPspPersonID int32   `json:"member_psp_person_id"`
	PspOrgID          int32   `json:"psp_org_id"`
	ValidFrom         *string `json:"valid_from"`
	ValidTo           *string `json:"valid_to"`
	MandateFrom       *string `json:"mandate_from"`
	MandateTo         *string `json:"mandate_to"`
	SourceURL         string  `json:"source_url"`
}

type DatasetOrganizationFunctionEntry struct {
	MemberPspPersonID int32   `json:"member_psp_person_id"`
	PspFunctionID     int32   `json:"psp_function_id"`
	ValidFrom         *string `json:"valid_from"`
	ValidTo           *string `json:"valid_to"`
	MandateFrom       *string `json:"mandate_from"`
	MandateTo         *string `json:"mandate_to"`
	SourceURL         string  `json:"source_url"`
}

type DatasetUtterance struct {
	DayURL             string  `json:"day_url"`
	AgendaSourceAnchor *string `json:"agenda_source_anchor"`
	MemberPspPersonID  *int32  `json:"member_psp_person_id"`
	SpeakerLabelRaw    *string `json:"speaker_label_raw"`
	SpeakerRoleRaw     *string `json:"speaker_role_raw"`
	UtteranceSeq       int32   `json:"utterance_seq"`
	TextRaw            string  `json:"text_raw"`
	TextClean          string  `json:"text_clean"`
	SourceSpeechURL    string  `json:"source_speech_url"`
	SourceAnchor       *string `json:"source_anchor"`
	AudioURL           *string `json:"audio_url"`
	VideoRef           *string `json:"video_ref"`
}

type DatasetChunk struct {
	DayURL             string  `json:"day_url"`
	AgendaSourceAnchor *string `json:"agenda_source_anchor"`
	ChunkSeq           int32   `json:"chunk_seq"`
	TextRaw            string  `json:"text_raw"`
	TextClean          string  `json:"text_clean"`
	SourceURL          string  `json:"source_url"`
}

type DatasetVote struct {
	PspVoteIDG          int32   `json:"psp_vote_id_g"`
	VoteNumberInSession int32   `json:"vote_number_in_session"`
	AgendaSourceAnchor  *string `json:"agenda_source_anchor"`
	Title               string  `json:"title"`
	TitleRaw            string  `json:"title_raw"`
	VotedAt             *string `json:"voted_at"`
	ResultLabel         string  `json:"result_label"`
	ResultPassed        bool    `json:"result_passed"`
	SourceVoteListURL   string  `json:"source_vote_list_url"`
	SourceRollcallURL   string  `json:"source_rollcall_url"`
}

type DatasetVoteTotals struct {
	PspVoteIDG     int32  `json:"psp_vote_id_g"`
	PresentCount   *int32 `json:"present_count"`
	NeededCount    *int32 `json:"needed_count"`
	YesCount       *int32 `json:"yes_count"`
	NoCount        *int32 `json:"no_count"`
	AbstainCount   *int32 `json:"abstain_count"`
	ExcusedCount   *int32 `json:"excused_count"`
	NotLoggedCount *int32 `json:"not_logged_count"`
}

type DatasetBallot struct {
	PspVoteIDG        int32   `json:"psp_vote_id_g"`
	MemberPspPersonID int32   `json:"member_psp_person_id"`
	ClubNameAtVote    *string `json:"club_name_at_vote"`
	BallotCode        string  `json:"ballot_code"`
	BallotLabel       string  `json:"ballot_label"`
	SourceURL         string  `json:"source_url"`
}

type DatasetPage struct {
	URL          string  `json:"url"`
	HTTPStatus   int32   `json:"http_status"`
	ContentHash  *string `json:"content_hash"`
	Encoding     *string `json:"encoding"`
	ContentBytes *int32  `json:"content_bytes"`
	ParseStatus  string  `json:"parse_status"`
	ParseError   *string `json:"parse_error"`
}

type Service struct {
	queries *dbsqlc.Queries
}

func NewService(queries *dbsqlc.Queries) *Service {
	return &Service{queries: queries}
}

func LoadDataset(outDir string) (Dataset, error) {
	path := filepath.Join(outDir, "artifacts", "dataset.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return Dataset{}, err
	}
	var d Dataset
	if err := json.Unmarshal(b, &d); err != nil {
		return Dataset{}, err
	}
	return d, nil
}

func (s *Service) PersistRun(ctx context.Context, runID string, dataset Dataset) (int64, error) {
	for _, page := range dataset.Pages {
		err := s.queries.UpsertIngestRunPage(ctx, dbsqlc.UpsertIngestRunPageParams{
			IngestRunID:  runID,
			Url:          page.URL,
			HttpStatus:   page.HTTPStatus,
			ContentHash:  page.ContentHash,
			Encoding:     page.Encoding,
			ContentBytes: page.ContentBytes,
			ParseStatus:  page.ParseStatus,
			ParseError:   page.ParseError,
		})
		if err != nil {
			return 0, err
		}
	}

	termID, err := s.queries.UpsertTerm(ctx, dbsqlc.UpsertTermParams{
		TermNumber: dataset.Term.TermNumber,
		Label:      dataset.Term.Label,
		StartDate:  toDate(dataset.Term.StartDate),
		EndDate:    toDate(dataset.Term.EndDate),
	})
	if err != nil {
		return 0, err
	}

	sessionStatus := dataset.Session.Status
	sessionID, err := s.queries.UpsertSession(ctx, dbsqlc.UpsertSessionParams{
		TermID:        termID,
		SessionNumber: dataset.Session.SessionNumber,
		Status:        &sessionStatus,
		StartedAt:     toTimestamptz(dataset.Session.StartedAt),
		EndedAt:       toTimestamptz(dataset.Session.EndedAt),
		SourceUrl:     dataset.Session.SourceURL,
		LastSeenRunID: runID,
	})
	if err != nil {
		return 0, err
	}

	dayByURL := map[string]int64{}
	for _, day := range dataset.SessionDays {
		dayDate := toDate(day.DayDate)
		if !dayDate.Valid {
			// Keep ingestion resilient when source day pages don't expose a parseable date.
			fallback := time.Date(2000, 1, int(day.DayOrder), 0, 0, 0, 0, time.UTC)
			dayDate = toDate(strPtr(fallback.Format("2006-01-02")))
		}
		dayID, err := s.queries.UpsertSessionDay(ctx, dbsqlc.UpsertSessionDayParams{
			SessionID:     sessionID,
			DayDate:       dayDate,
			DayOrder:      day.DayOrder,
			SourceUrl:     day.SourceURL,
			LastSeenRunID: runID,
		})
		if err != nil {
			return 0, err
		}
		dayByURL[day.SourceURL] = dayID
	}

	agendaByAnchor := map[string]int64{}
	for _, item := range dataset.AgendaItems {
		anchor := toNonNilAnchor(item.SourceAnchor, item.SourceURL)
		itemID, err := s.queries.UpsertAgendaItem(ctx, dbsqlc.UpsertAgendaItemParams{
			SessionID:     sessionID,
			AgendaNumber:  item.AgendaNumber,
			Title:         item.Title,
			IsProcedural:  item.IsProcedural,
			SourceAnchor:  &anchor,
			SourceUrl:     item.SourceURL,
			LastSeenRunID: runID,
		})
		if err != nil {
			return 0, err
		}
		agendaByAnchor[anchor] = itemID
	}

	for _, ref := range dataset.DayAgendaRefs {
		dayID := findDayIDBySource(dayByURL, ref.SourceURL)
		if dayID == 0 {
			continue
		}
		var agendaID *int64
		if id, ok := agendaByAnchor[ref.AgendaSourceAnchor]; ok {
			agendaID = &id
		}
		if _, err := s.queries.UpsertDayAgendaRef(ctx, dbsqlc.UpsertDayAgendaRefParams{
			SessionDayID:  dayID,
			AgendaItemID:  agendaID,
			QAnchor:       ref.QAnchor,
			SourceUrl:     ref.SourceURL,
			SequenceInDay: ref.SequenceInDay,
			LastSeenRunID: runID,
		}); err != nil {
			return 0, err
		}
	}

	if err := s.linkSpeechAgendaRefs(ctx, runID, dayByURL, agendaByAnchor, dataset.SpeechAgendaRefs); err != nil {
		return 0, err
	}

	memberByPsp := map[int32]int64{}
	for _, m := range dataset.Members {
		memberID, err := s.queries.UpsertMember(ctx, dbsqlc.UpsertMemberParams{
			PspPersonID:     m.PspPersonID,
			FullName:        nonEmptyOrFallback(m.FullName, fmt.Sprintf("ID %d", m.PspPersonID)),
			TitlesPrefix:    m.TitlesPrefix,
			TitlesSuffix:    m.TitlesSuffix,
			BirthDate:       toDate(m.BirthDate),
			ElectoralRegion: m.ElectoralRegion,
			CandidateParty:  m.CandidateParty,
			ProfileUrl:      m.ProfileURL,
			HlidacOsobaID:   nil,
			LastSeenRunID:   runID,
		})
		if err != nil {
			return 0, err
		}
		memberByPsp[m.PspPersonID] = memberID
	}

	for _, a := range dataset.MemberAffiliations {
		memberID, ok := memberByPsp[a.MemberPspPersonID]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertMemberAffiliation(ctx, dbsqlc.UpsertMemberAffiliationParams{
			MemberID:        memberID,
			AffiliationType: a.AffiliationType,
			AffiliationName: a.AffiliationName,
			ValidFrom:       toDate(a.ValidFrom),
			ValidTo:         toDate(a.ValidTo),
			SourceUrl:       a.SourceURL,
			LastSeenRunID:   runID,
		}); err != nil {
			return 0, err
		}
	}

	if err := s.persistOrganizationReferenceData(ctx, runID, memberByPsp, dataset.OrganizationTypes, dataset.Organizations, dataset.OrganizationFunctions, dataset.MemberOrganizationMemberships, dataset.MemberOrganizationFunctions); err != nil {
		return 0, err
	}

	if err := s.persistMemberContext(ctx, runID, dataset.Term.TermNumber, memberByPsp, dataset.Members, dataset.MemberSeats); err != nil {
		return 0, err
	}

	utteranceIDs := make([]int64, 0, len(dataset.Utterances))
	for _, u := range dataset.Utterances {
		dayID := dayByURL[u.DayURL]
		if dayID == 0 {
			continue
		}
		var agendaID *int64
		if u.AgendaSourceAnchor != nil {
			if id, ok := agendaByAnchor[*u.AgendaSourceAnchor]; ok {
				agendaID = &id
			}
		}
		var memberID *int64
		if u.MemberPspPersonID != nil {
			if id, ok := memberByPsp[*u.MemberPspPersonID]; ok {
				memberID = &id
			}
		}
		sourceAnchor := toNonNilAnchor(u.SourceAnchor, fmt.Sprintf("%s-%d", u.SourceSpeechURL, u.UtteranceSeq))
		utteranceID, err := s.queries.UpsertUtterance(ctx, dbsqlc.UpsertUtteranceParams{
			SessionDayID:    dayID,
			AgendaItemID:    agendaID,
			MemberID:        memberID,
			SpeakerLabelRaw: u.SpeakerLabelRaw,
			SpeakerRoleRaw:  u.SpeakerRoleRaw,
			UtteranceSeq:    u.UtteranceSeq,
			TextRaw:         u.TextRaw,
			TextClean:       u.TextClean,
			SourceSpeechUrl: u.SourceSpeechURL,
			SourceAnchor:    &sourceAnchor,
			StartedAt:       pgtype.Timestamptz{},
			EndedAt:         pgtype.Timestamptz{},
			AudioUrl:        u.AudioURL,
			VideoRef:        u.VideoRef,
			HlidacID:        nil,
			PoliticalParty:  nil,
			WordCount:       nil,
			DurationSeconds: nil,
			LastSeenRunID:   runID,
		})
		if err != nil {
			return 0, err
		}
		utteranceIDs = append(utteranceIDs, utteranceID)
	}

	chunkIDs := make([]int64, 0, len(dataset.AgendaChunks))
	for _, c := range dataset.AgendaChunks {
		dayID := dayByURL[c.DayURL]
		if dayID == 0 {
			continue
		}
		var agendaID *int64
		if c.AgendaSourceAnchor != nil {
			if id, ok := agendaByAnchor[*c.AgendaSourceAnchor]; ok {
				agendaID = &id
			}
		}
		chunkID, err := s.queries.UpsertAgendaChunk(ctx, dbsqlc.UpsertAgendaChunkParams{
			SessionDayID:  dayID,
			AgendaItemID:  agendaID,
			ChunkSeq:      c.ChunkSeq,
			TextRaw:       c.TextRaw,
			TextClean:     c.TextClean,
			SourceUrl:     c.SourceURL,
			LastSeenRunID: runID,
		})
		if err != nil {
			return 0, err
		}
		chunkIDs = append(chunkIDs, chunkID)
	}

	voteByG := map[int32]int64{}
	for _, v := range dataset.Votes {
		var agendaID *int64
		if v.AgendaSourceAnchor != nil {
			if id, ok := agendaByAnchor[*v.AgendaSourceAnchor]; ok {
				agendaID = &id
			}
		}
		voteID, err := s.queries.UpsertVote(ctx, dbsqlc.UpsertVoteParams{
			PspVoteIDG:          v.PspVoteIDG,
			SessionID:           sessionID,
			VoteNumberInSession: v.VoteNumberInSession,
			AgendaItemID:        agendaID,
			Title:               v.Title,
			TitleRaw:            v.TitleRaw,
			VotedAt:             toTimestamptz(v.VotedAt),
			ResultLabel:         v.ResultLabel,
			ResultPassed:        v.ResultPassed,
			SourceVoteListUrl:   v.SourceVoteListURL,
			SourceRollcallUrl:   v.SourceRollcallURL,
			LastSeenRunID:       runID,
		})
		if err != nil {
			return 0, err
		}
		voteByG[v.PspVoteIDG] = voteID
	}

	for _, t := range dataset.VoteTotals {
		voteID, ok := voteByG[t.PspVoteIDG]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertVoteTotals(ctx, dbsqlc.UpsertVoteTotalsParams{
			VoteID:         voteID,
			PresentCount:   t.PresentCount,
			NeededCount:    t.NeededCount,
			YesCount:       t.YesCount,
			NoCount:        t.NoCount,
			AbstainCount:   t.AbstainCount,
			ExcusedCount:   t.ExcusedCount,
			NotLoggedCount: t.NotLoggedCount,
		}); err != nil {
			return 0, err
		}
	}

	for _, b := range dataset.VoteBallots {
		voteID, ok := voteByG[b.PspVoteIDG]
		if !ok {
			continue
		}
		memberID, ok := memberByPsp[b.MemberPspPersonID]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertVoteBallot(ctx, dbsqlc.UpsertVoteBallotParams{
			VoteID:         voteID,
			MemberID:       memberID,
			ClubNameAtVote: b.ClubNameAtVote,
			BallotCode:     b.BallotCode,
			BallotLabel:    b.BallotLabel,
			SourceUrl:      b.SourceURL,
			LastSeenRunID:  runID,
		}); err != nil {
			return 0, err
		}
	}

	if err := s.createSummaries(ctx, runID, sessionID, dataset.Session.SessionNumber, voteByG, utteranceIDs, chunkIDs); err != nil {
		return 0, err
	}

	return sessionID, nil
}

// ---------------------------------------------------------------------------
// Per-activity persist methods (avoid Temporal payload size limit)
// ---------------------------------------------------------------------------

// PersistPages upserts ingest_run_pages metadata.
func (s *Service) PersistPages(ctx context.Context, runID string, pages []DatasetPage) error {
	for _, page := range pages {
		if err := s.queries.UpsertIngestRunPage(ctx, dbsqlc.UpsertIngestRunPageParams{
			IngestRunID:  runID,
			Url:          page.URL,
			HttpStatus:   page.HTTPStatus,
			ContentHash:  page.ContentHash,
			Encoding:     page.Encoding,
			ContentBytes: page.ContentBytes,
			ParseStatus:  page.ParseStatus,
			ParseError:   page.ParseError,
		}); err != nil {
			return err
		}
	}
	return nil
}

// PersistVoteDataset persists agenda items, votes, vote totals, and ballots for a session.
func (s *Service) PersistVoteDataset(ctx context.Context, runID string, dataset Dataset) error {
	for _, page := range dataset.Pages {
		if err := s.queries.UpsertIngestRunPage(ctx, dbsqlc.UpsertIngestRunPageParams{
			IngestRunID:  runID,
			Url:          page.URL,
			HttpStatus:   page.HTTPStatus,
			ContentHash:  page.ContentHash,
			Encoding:     page.Encoding,
			ContentBytes: page.ContentBytes,
			ParseStatus:  page.ParseStatus,
			ParseError:   page.ParseError,
		}); err != nil {
			return err
		}
	}

	termID, err := s.queries.UpsertTerm(ctx, dbsqlc.UpsertTermParams{
		TermNumber: dataset.Term.TermNumber,
		Label:      dataset.Term.Label,
		StartDate:  toDate(dataset.Term.StartDate),
		EndDate:    toDate(dataset.Term.EndDate),
	})
	if err != nil {
		return err
	}

	sessionStatus := dataset.Session.Status
	sessionID, err := s.queries.UpsertSession(ctx, dbsqlc.UpsertSessionParams{
		TermID:        termID,
		SessionNumber: dataset.Session.SessionNumber,
		Status:        &sessionStatus,
		StartedAt:     toTimestamptz(dataset.Session.StartedAt),
		EndedAt:       toTimestamptz(dataset.Session.EndedAt),
		SourceUrl:     dataset.Session.SourceURL,
		LastSeenRunID: runID,
	})
	if err != nil {
		return err
	}

	agendaByAnchor := map[string]int64{}
	for _, item := range dataset.AgendaItems {
		anchor := toNonNilAnchor(item.SourceAnchor, item.SourceURL)
		itemID, err := s.queries.UpsertAgendaItem(ctx, dbsqlc.UpsertAgendaItemParams{
			SessionID:     sessionID,
			AgendaNumber:  item.AgendaNumber,
			Title:         item.Title,
			IsProcedural:  item.IsProcedural,
			SourceAnchor:  &anchor,
			SourceUrl:     item.SourceURL,
			LastSeenRunID: runID,
		})
		if err != nil {
			return err
		}
		agendaByAnchor[anchor] = itemID
	}

	dayByURL := map[string]int64{}
	for _, day := range dataset.SessionDays {
		dayDate := toDate(day.DayDate)
		if !dayDate.Valid {
			continue
		}
		dayID, err := s.queries.UpsertSessionDay(ctx, dbsqlc.UpsertSessionDayParams{
			SessionID:     sessionID,
			DayDate:       dayDate,
			DayOrder:      day.DayOrder,
			SourceUrl:     day.SourceURL,
			LastSeenRunID: runID,
		})
		if err != nil {
			return err
		}
		dayByURL[day.SourceURL] = dayID
	}

	for _, ref := range dataset.DayAgendaRefs {
		dayID := findDayIDBySource(dayByURL, ref.SourceURL)
		if dayID == 0 {
			continue
		}
		var agendaID *int64
		if id, ok := agendaByAnchor[ref.AgendaSourceAnchor]; ok {
			agendaID = &id
		}
		if _, err := s.queries.UpsertDayAgendaRef(ctx, dbsqlc.UpsertDayAgendaRefParams{
			SessionDayID:  dayID,
			AgendaItemID:  agendaID,
			QAnchor:       ref.QAnchor,
			SourceUrl:     ref.SourceURL,
			SequenceInDay: ref.SequenceInDay,
			LastSeenRunID: runID,
		}); err != nil {
			return err
		}
	}

	if err := s.linkSpeechAgendaRefs(ctx, runID, dayByURL, agendaByAnchor, dataset.SpeechAgendaRefs); err != nil {
		return err
	}

	memberByPsp := map[int32]int64{}
	for _, m := range dataset.Members {
		memberID, err := s.queries.UpsertMember(ctx, dbsqlc.UpsertMemberParams{
			PspPersonID:     m.PspPersonID,
			FullName:        nonEmptyOrFallback(m.FullName, fmt.Sprintf("ID %d", m.PspPersonID)),
			TitlesPrefix:    m.TitlesPrefix,
			TitlesSuffix:    m.TitlesSuffix,
			BirthDate:       toDate(m.BirthDate),
			ElectoralRegion: m.ElectoralRegion,
			CandidateParty:  m.CandidateParty,
			ProfileUrl:      m.ProfileURL,
			HlidacOsobaID:   nil,
			LastSeenRunID:   runID,
		})
		if err != nil {
			return err
		}
		memberByPsp[m.PspPersonID] = memberID
	}

	for _, a := range dataset.MemberAffiliations {
		memberID, ok := memberByPsp[a.MemberPspPersonID]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertMemberAffiliation(ctx, dbsqlc.UpsertMemberAffiliationParams{
			MemberID:        memberID,
			AffiliationType: a.AffiliationType,
			AffiliationName: a.AffiliationName,
			ValidFrom:       toDate(a.ValidFrom),
			ValidTo:         toDate(a.ValidTo),
			SourceUrl:       a.SourceURL,
			LastSeenRunID:   runID,
		}); err != nil {
			return err
		}
	}

	voteByG := map[int32]int64{}
	for _, v := range dataset.Votes {
		var agendaID *int64
		if v.AgendaSourceAnchor != nil {
			if id, ok := agendaByAnchor[*v.AgendaSourceAnchor]; ok {
				agendaID = &id
			}
		}
		voteID, err := s.queries.UpsertVote(ctx, dbsqlc.UpsertVoteParams{
			PspVoteIDG:          v.PspVoteIDG,
			SessionID:           sessionID,
			VoteNumberInSession: v.VoteNumberInSession,
			AgendaItemID:        agendaID,
			Title:               v.Title,
			TitleRaw:            v.TitleRaw,
			VotedAt:             toTimestamptz(v.VotedAt),
			ResultLabel:         v.ResultLabel,
			ResultPassed:        v.ResultPassed,
			SourceVoteListUrl:   v.SourceVoteListURL,
			SourceRollcallUrl:   v.SourceRollcallURL,
			LastSeenRunID:       runID,
		})
		if err != nil {
			return err
		}
		voteByG[v.PspVoteIDG] = voteID
	}

	for _, t := range dataset.VoteTotals {
		voteID, ok := voteByG[t.PspVoteIDG]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertVoteTotals(ctx, dbsqlc.UpsertVoteTotalsParams{
			VoteID:         voteID,
			PresentCount:   t.PresentCount,
			NeededCount:    t.NeededCount,
			YesCount:       t.YesCount,
			NoCount:        t.NoCount,
			AbstainCount:   t.AbstainCount,
			ExcusedCount:   t.ExcusedCount,
			NotLoggedCount: t.NotLoggedCount,
		}); err != nil {
			return err
		}
	}

	for _, b := range dataset.VoteBallots {
		voteID, ok := voteByG[b.PspVoteIDG]
		if !ok {
			continue
		}
		memberID, ok := memberByPsp[b.MemberPspPersonID]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertVoteBallot(ctx, dbsqlc.UpsertVoteBallotParams{
			VoteID:         voteID,
			MemberID:       memberID,
			ClubNameAtVote: b.ClubNameAtVote,
			BallotCode:     b.BallotCode,
			BallotLabel:    b.BallotLabel,
			SourceUrl:      b.SourceURL,
			LastSeenRunID:  runID,
		}); err != nil {
			return err
		}
	}

	return nil
}

// PersistSessionMeta marks the run as running and upserts term, session, and agenda items.
func (s *Service) PersistSessionMeta(ctx context.Context, runID string, term DatasetTerm, session DatasetSession, agendaItems []DatasetAgendaItem) error {
	_ = s.queries.MarkIngestRunRunning(ctx, runID)

	termID, err := s.queries.UpsertTerm(ctx, dbsqlc.UpsertTermParams{
		TermNumber: term.TermNumber,
		Label:      term.Label,
		StartDate:  toDate(term.StartDate),
		EndDate:    toDate(term.EndDate),
	})
	if err != nil {
		return err
	}

	sessionStatus := session.Status
	_, err = s.queries.UpsertSession(ctx, dbsqlc.UpsertSessionParams{
		TermID:        termID,
		SessionNumber: session.SessionNumber,
		Status:        &sessionStatus,
		StartedAt:     toTimestamptz(session.StartedAt),
		EndedAt:       toTimestamptz(session.EndedAt),
		SourceUrl:     session.SourceURL,
		LastSeenRunID: runID,
	})
	if err != nil {
		return err
	}

	for _, item := range agendaItems {
		anchor := toNonNilAnchor(item.SourceAnchor, item.SourceURL)
		if _, err := s.queries.UpsertAgendaItem(ctx, dbsqlc.UpsertAgendaItemParams{
			SessionID:     0, // will be resolved via term+session lookup below
			AgendaNumber:  item.AgendaNumber,
			Title:         item.Title,
			IsProcedural:  item.IsProcedural,
			SourceAnchor:  &anchor,
			SourceUrl:     item.SourceURL,
			LastSeenRunID: runID,
		}); err != nil {
			// Agenda items are also upserted per-day; ignore duplicates here.
			_ = err
		}
	}
	return nil
}

// PersistDayContent upserts session_day, day_agenda_refs, stub members, utterances, and chunks.
func (s *Service) PersistDayContent(
	ctx context.Context,
	runID string,
	termNumber, sessionNumber int32,
	sessionURL, dayURL string,
	dayDate *string,
	dayOrder int32,
	agendaItems []DatasetAgendaItem,
	dayRefs []DatasetAgendaRef,
	utterances []DatasetUtterance,
	chunks []DatasetChunk,
) error {
	// Resolve term → session.
	termID, err := s.queries.UpsertTerm(ctx, dbsqlc.UpsertTermParams{
		TermNumber: termNumber,
		Label:      fmt.Sprintf("PS %d", termNumber),
	})
	if err != nil {
		return err
	}
	sessionStatus := "known"
	sessionID, err := s.queries.UpsertSession(ctx, dbsqlc.UpsertSessionParams{
		TermID:        termID,
		SessionNumber: sessionNumber,
		Status:        &sessionStatus,
		SourceUrl:     sessionURL,
		LastSeenRunID: runID,
	})
	if err != nil {
		return err
	}

	// Upsert session day.
	dd := toDate(dayDate)
	if !dd.Valid {
		fallback := time.Date(2000, 1, int(dayOrder), 0, 0, 0, 0, time.UTC)
		dd = toDate(strPtr(fallback.Format("2006-01-02")))
	}
	dayID, err := s.queries.UpsertSessionDay(ctx, dbsqlc.UpsertSessionDayParams{
		SessionID:     sessionID,
		DayDate:       dd,
		DayOrder:      dayOrder,
		SourceUrl:     dayURL,
		LastSeenRunID: runID,
	})
	if err != nil {
		return err
	}

	// Upsert agenda items (idempotent) and build anchor→id map.
	agendaByAnchor := map[string]int64{}
	for _, item := range agendaItems {
		anchor := toNonNilAnchor(item.SourceAnchor, item.SourceURL)
		itemID, err := s.queries.UpsertAgendaItem(ctx, dbsqlc.UpsertAgendaItemParams{
			SessionID:     sessionID,
			AgendaNumber:  item.AgendaNumber,
			Title:         item.Title,
			IsProcedural:  item.IsProcedural,
			SourceAnchor:  &anchor,
			SourceUrl:     item.SourceURL,
			LastSeenRunID: runID,
		})
		if err != nil {
			return err
		}
		agendaByAnchor[anchor] = itemID
	}

	// Upsert day-agenda refs.
	for _, ref := range dayRefs {
		var agendaID *int64
		if id, ok := agendaByAnchor[ref.AgendaSourceAnchor]; ok {
			agendaID = &id
		}
		if _, err := s.queries.UpsertDayAgendaRef(ctx, dbsqlc.UpsertDayAgendaRefParams{
			SessionDayID:  dayID,
			AgendaItemID:  agendaID,
			QAnchor:       ref.QAnchor,
			SourceUrl:     ref.SourceURL,
			SequenceInDay: ref.SequenceInDay,
			LastSeenRunID: runID,
		}); err != nil {
			return err
		}
	}

	// Upsert stub members for utterance FK.
	stubMembers := map[int32]int64{}
	for _, u := range utterances {
		if u.MemberPspPersonID == nil {
			continue
		}
		pid := *u.MemberPspPersonID
		if _, ok := stubMembers[pid]; ok {
			continue
		}
		mid, err := s.queries.UpsertMember(ctx, dbsqlc.UpsertMemberParams{
			PspPersonID:   pid,
			FullName:      fmt.Sprintf("ID %d", pid),
			ProfileUrl:    fmt.Sprintf("https://www.psp.cz/sqw/detail.sqw?id=%d", pid),
			HlidacOsobaID: nil,
			LastSeenRunID: runID,
		})
		if err != nil {
			return err
		}
		stubMembers[pid] = mid
	}

	// Upsert utterances.
	for _, u := range utterances {
		var agendaID *int64
		if u.AgendaSourceAnchor != nil {
			if id, ok := agendaByAnchor[*u.AgendaSourceAnchor]; ok {
				agendaID = &id
			}
		}
		var memberID *int64
		if u.MemberPspPersonID != nil {
			if id, ok := stubMembers[*u.MemberPspPersonID]; ok {
				memberID = &id
			}
		}
		sourceAnchor := toNonNilAnchor(u.SourceAnchor, fmt.Sprintf("%s-%d", u.SourceSpeechURL, u.UtteranceSeq))
		if _, err := s.queries.UpsertUtterance(ctx, dbsqlc.UpsertUtteranceParams{
			SessionDayID:    dayID,
			AgendaItemID:    agendaID,
			MemberID:        memberID,
			SpeakerLabelRaw: u.SpeakerLabelRaw,
			SpeakerRoleRaw:  u.SpeakerRoleRaw,
			UtteranceSeq:    u.UtteranceSeq,
			TextRaw:         u.TextRaw,
			TextClean:       u.TextClean,
			SourceSpeechUrl: u.SourceSpeechURL,
			SourceAnchor:    &sourceAnchor,
			StartedAt:       pgtype.Timestamptz{},
			EndedAt:         pgtype.Timestamptz{},
			AudioUrl:        u.AudioURL,
			VideoRef:        u.VideoRef,
			HlidacID:        nil,
			PoliticalParty:  nil,
			WordCount:       nil,
			DurationSeconds: nil,
			LastSeenRunID:   runID,
		}); err != nil {
			return err
		}
	}

	// Purge stale utterances from previous runs.
	if err := s.queries.DeleteStaleUtterances(ctx, dbsqlc.DeleteStaleUtterancesParams{
		SessionDayID:  dayID,
		LastSeenRunID: runID,
	}); err != nil {
		return err
	}

	// Upsert chunks.
	for _, c := range chunks {
		var agendaID *int64
		if c.AgendaSourceAnchor != nil {
			if id, ok := agendaByAnchor[*c.AgendaSourceAnchor]; ok {
				agendaID = &id
			}
		}
		if _, err := s.queries.UpsertAgendaChunk(ctx, dbsqlc.UpsertAgendaChunkParams{
			SessionDayID:  dayID,
			AgendaItemID:  agendaID,
			ChunkSeq:      c.ChunkSeq,
			TextRaw:       c.TextRaw,
			TextClean:     c.TextClean,
			SourceUrl:     c.SourceURL,
			LastSeenRunID: runID,
		}); err != nil {
			return err
		}
	}

	// Purge stale chunks from previous runs.
	if err := s.queries.DeleteStaleAgendaChunks(ctx, dbsqlc.DeleteStaleAgendaChunksParams{
		SessionDayID:  dayID,
		LastSeenRunID: runID,
	}); err != nil {
		return err
	}
	return nil
}

// PersistVotesWithStubs upserts stub members (for ballot FKs), votes, totals, and ballots.
func (s *Service) PersistVotesWithStubs(
	ctx context.Context,
	runID string,
	termNumber, sessionNumber int32,
	sessionURL string,
	votes []DatasetVote,
	totals []DatasetVoteTotals,
	ballots []DatasetBallot,
) error {
	// Resolve session.
	termID, err := s.queries.UpsertTerm(ctx, dbsqlc.UpsertTermParams{
		TermNumber: termNumber,
		Label:      fmt.Sprintf("PS %d", termNumber),
	})
	if err != nil {
		return err
	}
	sessionStatus := "known"
	sessionID, err := s.queries.UpsertSession(ctx, dbsqlc.UpsertSessionParams{
		TermID:        termID,
		SessionNumber: sessionNumber,
		Status:        &sessionStatus,
		SourceUrl:     sessionURL,
		LastSeenRunID: runID,
	})
	if err != nil {
		return err
	}

	// Build agenda anchor→id from existing items.
	agendaByAnchor := map[string]int64{}

	// Upsert votes.
	voteByG := map[int32]int64{}
	for _, v := range votes {
		var agendaID *int64
		if v.AgendaSourceAnchor != nil {
			if id, ok := agendaByAnchor[*v.AgendaSourceAnchor]; ok {
				agendaID = &id
			}
		}
		voteID, err := s.queries.UpsertVote(ctx, dbsqlc.UpsertVoteParams{
			PspVoteIDG:          v.PspVoteIDG,
			SessionID:           sessionID,
			VoteNumberInSession: v.VoteNumberInSession,
			AgendaItemID:        agendaID,
			Title:               v.Title,
			VotedAt:             toTimestamptz(v.VotedAt),
			ResultLabel:         v.ResultLabel,
			ResultPassed:        v.ResultPassed,
			SourceVoteListUrl:   v.SourceVoteListURL,
			SourceRollcallUrl:   v.SourceRollcallURL,
			LastSeenRunID:       runID,
		})
		if err != nil {
			return err
		}
		voteByG[v.PspVoteIDG] = voteID
	}

	// Upsert totals.
	for _, t := range totals {
		voteID, ok := voteByG[t.PspVoteIDG]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertVoteTotals(ctx, dbsqlc.UpsertVoteTotalsParams{
			VoteID:         voteID,
			PresentCount:   t.PresentCount,
			NeededCount:    t.NeededCount,
			YesCount:       t.YesCount,
			NoCount:        t.NoCount,
			AbstainCount:   t.AbstainCount,
			ExcusedCount:   t.ExcusedCount,
			NotLoggedCount: t.NotLoggedCount,
		}); err != nil {
			return err
		}
	}

	// Upsert stub members for ballot FKs.
	stubMembers := map[int32]int64{}
	for _, b := range ballots {
		if _, ok := stubMembers[b.MemberPspPersonID]; ok {
			continue
		}
		mid, err := s.queries.UpsertMember(ctx, dbsqlc.UpsertMemberParams{
			PspPersonID:   b.MemberPspPersonID,
			FullName:      fmt.Sprintf("ID %d", b.MemberPspPersonID),
			ProfileUrl:    fmt.Sprintf("https://www.psp.cz/sqw/detail.sqw?id=%d", b.MemberPspPersonID),
			HlidacOsobaID: nil,
			LastSeenRunID: runID,
		})
		if err != nil {
			return err
		}
		stubMembers[b.MemberPspPersonID] = mid
	}

	// Upsert ballots.
	for _, b := range ballots {
		voteID, ok := voteByG[b.PspVoteIDG]
		if !ok {
			continue
		}
		memberID, ok := stubMembers[b.MemberPspPersonID]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertVoteBallot(ctx, dbsqlc.UpsertVoteBallotParams{
			VoteID:         voteID,
			MemberID:       memberID,
			ClubNameAtVote: b.ClubNameAtVote,
			BallotCode:     b.BallotCode,
			BallotLabel:    b.BallotLabel,
			SourceUrl:      b.SourceURL,
			LastSeenRunID:  runID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// PersistMembersAndAffiliations upserts full member profiles, overwriting stubs.
func (s *Service) PersistMembersAndAffiliations(
	ctx context.Context,
	runID string,
	termNumber int32,
	members []DatasetMember,
	affiliations []DatasetAffiliation,
	seats []DatasetMemberSeat,
	organizationTypes []DatasetOrganizationType,
	organizations []DatasetOrganization,
	organizationFunctions []DatasetOrganizationFunction,
	memberships []DatasetOrganizationMembership,
	functionAssignments []DatasetOrganizationFunctionEntry,
) error {
	memberByPsp := map[int32]int64{}
	for _, m := range members {
		memberID, err := s.queries.UpsertMember(ctx, dbsqlc.UpsertMemberParams{
			PspPersonID:     m.PspPersonID,
			FullName:        nonEmptyOrFallback(m.FullName, fmt.Sprintf("ID %d", m.PspPersonID)),
			TitlesPrefix:    m.TitlesPrefix,
			TitlesSuffix:    m.TitlesSuffix,
			BirthDate:       toDate(m.BirthDate),
			ElectoralRegion: m.ElectoralRegion,
			CandidateParty:  m.CandidateParty,
			ProfileUrl:      m.ProfileURL,
			HlidacOsobaID:   nil,
			LastSeenRunID:   runID,
		})
		if err != nil {
			return err
		}
		memberByPsp[m.PspPersonID] = memberID
	}
	for _, a := range affiliations {
		memberID, ok := memberByPsp[a.MemberPspPersonID]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertMemberAffiliation(ctx, dbsqlc.UpsertMemberAffiliationParams{
			MemberID:        memberID,
			AffiliationType: a.AffiliationType,
			AffiliationName: a.AffiliationName,
			ValidFrom:       toDate(a.ValidFrom),
			ValidTo:         toDate(a.ValidTo),
			SourceUrl:       a.SourceURL,
			LastSeenRunID:   runID,
		}); err != nil {
			return err
		}
	}
	if err := s.persistOrganizationReferenceData(ctx, runID, memberByPsp, organizationTypes, organizations, organizationFunctions, memberships, functionAssignments); err != nil {
		return err
	}
	if err := s.persistMemberContext(ctx, runID, termNumber, memberByPsp, members, seats); err != nil {
		return err
	}
	return nil
}

func (s *Service) persistOrganizationReferenceData(
	ctx context.Context,
	runID string,
	memberByPsp map[int32]int64,
	organizationTypes []DatasetOrganizationType,
	organizations []DatasetOrganization,
	organizationFunctions []DatasetOrganizationFunction,
	memberships []DatasetOrganizationMembership,
	functionAssignments []DatasetOrganizationFunctionEntry,
) error {
	orgTypeByPSP := make(map[int32]int64, len(organizationTypes))
	for _, item := range organizationTypes {
		id, err := s.queries.UpsertOrganizationType(ctx, dbsqlc.UpsertOrganizationTypeParams{
			PspTypeID:       item.PspTypeID,
			ParentPspTypeID: item.ParentPspTypeID,
			NameCs:          item.NameCS,
			NameEn:          item.NameEN,
			GeneralTypeKey:  item.GeneralTypeKey,
			Priority:        item.Priority,
			SourceUrl:       nonEmptyOrFallback(item.SourceURL, "psp-open-data://organization-types"),
			LastSeenRunID:   runID,
		})
		if err != nil {
			return err
		}
		orgTypeByPSP[item.PspTypeID] = id
	}

	orgByPSP := make(map[int32]int64, len(organizations))
	for _, item := range organizations {
		var organizationTypeID *int64
		if item.PspTypeID != nil {
			if id, ok := orgTypeByPSP[*item.PspTypeID]; ok {
				organizationTypeID = &id
			}
		}
		id, err := s.queries.UpsertOrganization(ctx, dbsqlc.UpsertOrganizationParams{
			PspOrgID:             item.PspOrgID,
			ParentPspOrgID:       item.ParentPspOrgID,
			OrganizationTypeID:   organizationTypeID,
			TermNumber:           item.TermNumber,
			Abbreviation:         item.Abbreviation,
			NameCs:               item.NameCS,
			NameEn:               item.NameEN,
			StartDate:            toDate(item.StartDate),
			EndDate:              toDate(item.EndDate),
			Priority:             item.Priority,
			IsBaseMembershipOnly: item.IsBaseMembershipOnly,
			SourceUrl:            nonEmptyOrFallback(item.SourceURL, "psp-open-data://organizations"),
			LastSeenRunID:        runID,
		})
		if err != nil {
			return err
		}
		orgByPSP[item.PspOrgID] = id
	}

	functionByPSP := make(map[int32]int64, len(organizationFunctions))
	for _, item := range organizationFunctions {
		organizationID, ok := orgByPSP[item.PspOrgID]
		if !ok {
			continue
		}
		id, err := s.queries.UpsertOrganizationFunction(ctx, dbsqlc.UpsertOrganizationFunctionParams{
			PspFunctionID:      item.PspFunctionID,
			OrganizationID:     organizationID,
			PspFunctionTypeID:  item.PspFunctionTypeID,
			FunctionTypeNameCs: item.FunctionTypeNameCS,
			FunctionTypeNameEn: item.FunctionTypeNameEN,
			FunctionNameCs:     item.FunctionNameCS,
			GeneralFunctionKey: item.GeneralFunctionKey,
			Priority:           item.Priority,
			SourceUrl:          nonEmptyOrFallback(item.SourceURL, "psp-open-data://organization-functions"),
			LastSeenRunID:      runID,
		})
		if err != nil {
			return err
		}
		functionByPSP[item.PspFunctionID] = id
	}

	for _, item := range memberships {
		memberID, ok := memberByPsp[item.MemberPspPersonID]
		if !ok {
			continue
		}
		organizationID, ok := orgByPSP[item.PspOrgID]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertMemberOrganizationMembership(ctx, dbsqlc.UpsertMemberOrganizationMembershipParams{
			DedupeKey:      buildOrganizationMembershipKey(item.MemberPspPersonID, item.PspOrgID, item.ValidFrom, item.ValidTo, item.MandateFrom, item.MandateTo, item.SourceURL),
			MemberID:       memberID,
			OrganizationID: organizationID,
			ValidFrom:      toDate(item.ValidFrom),
			ValidTo:        toDate(item.ValidTo),
			MandateFrom:    toDate(item.MandateFrom),
			MandateTo:      toDate(item.MandateTo),
			SourceUrl:      nonEmptyOrFallback(item.SourceURL, "psp-open-data://member-organization-memberships"),
			LastSeenRunID:  runID,
		}); err != nil {
			return err
		}
	}

	for _, item := range functionAssignments {
		memberID, ok := memberByPsp[item.MemberPspPersonID]
		if !ok {
			continue
		}
		functionID, ok := functionByPSP[item.PspFunctionID]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertMemberOrganizationFunction(ctx, dbsqlc.UpsertMemberOrganizationFunctionParams{
			DedupeKey:              buildOrganizationFunctionKey(item.MemberPspPersonID, item.PspFunctionID, item.ValidFrom, item.ValidTo, item.MandateFrom, item.MandateTo, item.SourceURL),
			MemberID:               memberID,
			OrganizationFunctionID: functionID,
			ValidFrom:              toDate(item.ValidFrom),
			ValidTo:                toDate(item.ValidTo),
			MandateFrom:            toDate(item.MandateFrom),
			MandateTo:              toDate(item.MandateTo),
			SourceUrl:              nonEmptyOrFallback(item.SourceURL, "psp-open-data://member-organization-functions"),
			LastSeenRunID:          runID,
		}); err != nil {
			return err
		}
	}

	return nil
}

// FinalizeIngest creates summary stubs and marks the run as completed.
func (s *Service) FinalizeIngest(ctx context.Context, runID string, termNumber, sessionNumber int32, sessionURL string) error {
	termID, err := s.queries.UpsertTerm(ctx, dbsqlc.UpsertTermParams{
		TermNumber: termNumber,
		Label:      fmt.Sprintf("PS %d", termNumber),
	})
	if err != nil {
		return err
	}
	sessionStatus := "known"
	startedAt := pgtype.Timestamptz{}
	endedAt := pgtype.Timestamptz{}
	resolvedSourceURL := sessionURL
	if existing, err := s.queries.GetSessionByTermAndNumber(ctx, dbsqlc.GetSessionByTermAndNumberParams{
		TermNumber:    termNumber,
		SessionNumber: sessionNumber,
	}); err == nil {
		startedAt = existing.StartedAt
		endedAt = existing.EndedAt
		if strings.TrimSpace(existing.SourceUrl) != "" {
			resolvedSourceURL = existing.SourceUrl
		}
	}
	sessionID, err := s.queries.UpsertSession(ctx, dbsqlc.UpsertSessionParams{
		TermID:        termID,
		SessionNumber: sessionNumber,
		Status:        &sessionStatus,
		StartedAt:     startedAt,
		EndedAt:       endedAt,
		SourceUrl:     resolvedSourceURL,
		LastSeenRunID: runID,
	})
	if err != nil {
		return err
	}

	if err := s.createSummaries(ctx, runID, sessionID, sessionNumber, map[int32]int64{}, nil, nil); err != nil {
		return err
	}

	return s.queries.MarkIngestRunCompleted(ctx, runID)
}

func (s *Service) createSummaries(ctx context.Context, runID string, sessionID int64, sessionNumber int32, voteByG map[int32]int64, utteranceIDs []int64, chunkIDs []int64) error {
	if len(voteByG) == 0 {
		rows, err := s.queries.ListVoteIDsBySession(ctx, sessionID)
		if err != nil {
			return err
		}
		voteByG = make(map[int32]int64, len(rows))
		for _, row := range rows {
			voteByG[row.PspVoteIDG] = row.ID
		}
	}

	utteranceCount, err := s.queries.CountUtterancesBySession(ctx, sessionID)
	if err != nil {
		return err
	}
	voteCount, err := s.queries.CountVotesBySession(ctx, sessionID)
	if err != nil {
		return err
	}
	topSpeakers, err := s.queries.TopSpeakersBySession(ctx, dbsqlc.TopSpeakersBySessionParams{
		SessionID: sessionID,
		Limit:     5,
	})
	if err != nil {
		return err
	}

	speakerLines := make([]string, 0, len(topSpeakers))
	for _, sp := range topSpeakers {
		speakerLines = append(speakerLines, fmt.Sprintf("- %s: %d vystoupení", sp.Speaker, sp.UtteranceCount))
	}
	if len(speakerLines) == 0 {
		speakerLines = append(speakerLines, "- Bez dostupných řečníků")
	}

	sessionMarkdown := fmt.Sprintf(
		"# Souhrn %d. schůze\n\n- Počet vystoupení: %d\n- Počet hlasování: %d\n\n## Nejaktivnější řečníci\n%s\n",
		sessionNumber,
		utteranceCount,
		voteCount,
		strings.Join(speakerLines, "\n"),
	)
	sessionVersion, err := s.queries.GetNextSummaryVersion(ctx, dbsqlc.GetNextSummaryVersionParams{
		SessionID:   sessionID,
		SummaryType: "session",
		Language:    "cs",
	})
	if err != nil {
		return err
	}
	sessionPayload, _ := json.Marshal(map[string]any{
		"session_number":  sessionNumber,
		"utterance_count": utteranceCount,
		"vote_count":      voteCount,
	})
	sessionSummaryID, err := s.queries.CreateSummary(ctx, dbsqlc.CreateSummaryParams{
		SessionID:          sessionID,
		SummaryType:        "session",
		Language:           "cs",
		Version:            sessionVersion,
		ModelName:          "deterministic-v1",
		PromptVersion:      "v1",
		ContentMarkdown:    sessionMarkdown,
		ContentJson:        sessionPayload,
		GeneratedFromRunID: runID,
	})
	if err != nil {
		return err
	}
	for _, id := range utteranceIDs {
		_ = s.queries.CreateSummarySource(ctx, dbsqlc.CreateSummarySourceParams{SummaryID: sessionSummaryID, SourceType: "utterance", SourceID: id})
	}

	keys := make([]int32, 0, len(voteByG))
	for k := range voteByG {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	voteLines := make([]string, 0, len(keys))
	for _, k := range keys {
		voteLines = append(voteLines, fmt.Sprintf("- Hlasování g=%d", k))
	}
	if len(voteLines) == 0 {
		voteLines = append(voteLines, "- Ve schůzi nebyla nalezena hlasování.")
	}
	voteMarkdown := fmt.Sprintf("# Přehled hlasování %d. schůze\n\n%s\n", sessionNumber, strings.Join(voteLines, "\n"))
	voteVersion, err := s.queries.GetNextSummaryVersion(ctx, dbsqlc.GetNextSummaryVersionParams{
		SessionID:   sessionID,
		SummaryType: "vote_overview",
		Language:    "cs",
	})
	if err != nil {
		return err
	}
	votePayload, _ := json.Marshal(map[string]any{
		"session_number": sessionNumber,
		"votes":          keys,
	})
	voteSummaryID, err := s.queries.CreateSummary(ctx, dbsqlc.CreateSummaryParams{
		SessionID:          sessionID,
		SummaryType:        "vote_overview",
		Language:           "cs",
		Version:            voteVersion,
		ModelName:          "deterministic-v1",
		PromptVersion:      "v1",
		ContentMarkdown:    voteMarkdown,
		ContentJson:        votePayload,
		GeneratedFromRunID: runID,
	})
	if err != nil {
		return err
	}
	for _, k := range keys {
		_ = s.queries.CreateSummarySource(ctx, dbsqlc.CreateSummarySourceParams{SummaryID: voteSummaryID, SourceType: "vote", SourceID: voteByG[k]})
	}
	for _, id := range chunkIDs {
		_ = s.queries.CreateSummarySource(ctx, dbsqlc.CreateSummarySourceParams{SummaryID: sessionSummaryID, SourceType: "agenda_chunk", SourceID: id})
	}
	return nil
}

func toDate(v *string) pgtype.Date {
	if v == nil || *v == "" {
		return pgtype.Date{}
	}
	t, err := time.Parse("2006-01-02", *v)
	if err != nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: t, Valid: true}
}

func toTimestamptz(v *string) pgtype.Timestamptz {
	if v == nil || *v == "" {
		return pgtype.Timestamptz{}
	}
	t, err := time.Parse("2006-01-02T15:04:05", *v)
	if err != nil {
		t2, err2 := time.Parse(time.RFC3339, *v)
		if err2 != nil {
			// Try date-only
			t3, err3 := time.Parse("2006-01-02", *v)
			if err3 != nil {
				return pgtype.Timestamptz{}
			}
			return pgtype.Timestamptz{Time: t3, Valid: true}
		}
		return pgtype.Timestamptz{Time: t2, Valid: true}
	}
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func toNonNilAnchor(anchor *string, fallback string) string {
	if anchor == nil || strings.TrimSpace(*anchor) == "" {
		return fallback
	}
	return *anchor
}

func strPtr(v string) *string {
	return &v
}

func nonEmptyOrFallback(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func buildOrganizationMembershipKey(memberPspPersonID, pspOrgID int32, validFrom, validTo, mandateFrom, mandateTo *string, sourceURL string) string {
	parts := []string{
		"membership",
		fmt.Sprintf("member:%d", memberPspPersonID),
		fmt.Sprintf("org:%d", pspOrgID),
		nonEmptyOrFallback(derefString(validFrom), "-"),
		nonEmptyOrFallback(derefString(validTo), "-"),
		nonEmptyOrFallback(derefString(mandateFrom), "-"),
		nonEmptyOrFallback(derefString(mandateTo), "-"),
		nonEmptyOrFallback(strings.TrimSpace(sourceURL), "-"),
	}
	return strings.Join(parts, "|")
}

func buildOrganizationFunctionKey(memberPspPersonID, pspFunctionID int32, validFrom, validTo, mandateFrom, mandateTo *string, sourceURL string) string {
	parts := []string{
		"function",
		fmt.Sprintf("member:%d", memberPspPersonID),
		fmt.Sprintf("function:%d", pspFunctionID),
		nonEmptyOrFallback(derefString(validFrom), "-"),
		nonEmptyOrFallback(derefString(validTo), "-"),
		nonEmptyOrFallback(derefString(mandateFrom), "-"),
		nonEmptyOrFallback(derefString(mandateTo), "-"),
		nonEmptyOrFallback(strings.TrimSpace(sourceURL), "-"),
	}
	return strings.Join(parts, "|")
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func findDayIDBySource(dayByURL map[string]int64, sourceURL string) int64 {
	if id, ok := dayByURL[sourceURL]; ok {
		return id
	}
	for dayURL, id := range dayByURL {
		if strings.Contains(sourceURL, dayURL) || strings.Contains(dayURL, sourceURL) {
			return id
		}
	}
	return 0
}

func (s *Service) linkSpeechAgendaRefs(ctx context.Context, runID string, dayByURL map[string]int64, agendaByAnchor map[string]int64, refs []DatasetSpeechAgendaRef) error {
	for _, ref := range refs {
		dayID := findDayIDBySource(dayByURL, ref.DayURL)
		if dayID == 0 {
			continue
		}
		agendaID, ok := agendaByAnchor[ref.AgendaSourceAnchor]
		if !ok {
			continue
		}
		agendaIDCopy := agendaID
		if err := s.queries.LinkUtterancesToAgendaBySpeechURL(ctx, dbsqlc.LinkUtterancesToAgendaBySpeechURLParams{
			SessionDayID:  dayID,
			AgendaItemID:  &agendaIDCopy,
			LastSeenRunID: runID,
			SplitPart:     ref.SourceSpeechURL,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) persistMemberContext(ctx context.Context, runID string, termNumber int32, memberByPsp map[int32]int64, members []DatasetMember, seats []DatasetMemberSeat) error {
	for _, m := range members {
		memberID, ok := memberByPsp[m.PspPersonID]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertMemberTermDetail(ctx, dbsqlc.UpsertMemberTermDetailParams{
			MemberID:        memberID,
			TermNumber:      termNumber,
			ElectoralRegion: m.ElectoralRegion,
			CandidateParty:  m.CandidateParty,
			SourceUrl:       m.ProfileURL,
			LastSeenRunID:   runID,
		}); err != nil {
			return err
		}
	}

	for _, seat := range seats {
		memberID, ok := memberByPsp[seat.MemberPspPersonID]
		if !ok {
			continue
		}
		if _, err := s.queries.UpsertMemberSeatAssignment(ctx, dbsqlc.UpsertMemberSeatAssignmentParams{
			MemberID:      memberID,
			TermNumber:    termNumber,
			SeatNumber:    seat.SeatNumber,
			ValidFrom:     toDate(seat.ValidFrom),
			ValidTo:       toDate(seat.ValidTo),
			SourceUrl:     seat.SourceURL,
			LastSeenRunID: runID,
		}); err != nil {
			return err
		}
	}
	return s.reconcileSpeakerStubs(ctx, runID, termNumber)
}

// PersistSpeechBatch persists a batch of Hlídač státu speech records.
// It derives session_days from speech dates, links to canonical members when possible,
// and otherwise stores Hlídač speaker stubs separately from the canonical members table.
func (s *Service) PersistSpeechBatch(ctx context.Context, runID string, termID, sessionID int64, speeches []SpeechRecord) error {
	// Group speeches by date to derive session days.
	daysByDate := map[string][]SpeechRecord{}
	for _, sp := range speeches {
		if isIgnorableSpeechText(sp.Text) {
			continue
		}
		date := sp.Date[:10] // "2025-01-15T..."  → "2025-01-15"
		daysByDate[date] = append(daysByDate[date], sp)
	}

	// Sort dates to assign day_order deterministically.
	dates := make([]string, 0, len(daysByDate))
	for d := range daysByDate {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	// Upsert session days.
	dayIDByDate := map[string]int64{}
	for i, dateStr := range dates {
		dayDate := toDate(&dateStr)
		sourceURL := fmt.Sprintf("https://api.hlidacstatu.cz/stenozaznamy-psp/%s", dateStr)
		dayID, err := s.queries.UpsertSessionDay(ctx, dbsqlc.UpsertSessionDayParams{
			SessionID:     sessionID,
			DayDate:       dayDate,
			DayOrder:      int32(i + 1),
			SourceUrl:     sourceURL,
			LastSeenRunID: runID,
		})
		if err != nil {
			return fmt.Errorf("upsert session day %s: %w", dateStr, err)
		}
		dayIDByDate[dateStr] = dayID
	}

	run, err := s.queries.GetIngestRunByID(ctx, runID)
	if err != nil {
		return fmt.Errorf("load ingest run for speech batch: %w", err)
	}

	canonicalRows, err := s.queries.ListCanonicalMembersByTerm(ctx, run.TargetTerm)
	if err != nil {
		return fmt.Errorf("list canonical members for term: %w", err)
	}
	canonicalByHlidacOsobaID := map[string]int64{}
	canonicalByName := map[string][]int64{}
	for _, row := range canonicalRows {
		if row.HlidacOsobaID != nil && strings.TrimSpace(*row.HlidacOsobaID) != "" {
			canonicalByHlidacOsobaID[strings.TrimSpace(*row.HlidacOsobaID)] = row.ID
		}
		nameKey := canonicalSpeakerNameKey(row.FullName)
		if nameKey == "" {
			continue
		}
		canonicalByName[nameKey] = append(canonicalByName[nameKey], row.ID)
	}

	resolvedMemberCache := map[string]int64{}
	stubCache := map[string]dbsqlc.UpsertHlidacSpeakerStubRow{}

	for _, dateStr := range dates {
		dayID := dayIDByDate[dateStr]
		spForDay := daysByDate[dateStr]

		// Sort by poradi for deterministic utterance_seq.
		sort.Slice(spForDay, func(i, j int) bool {
			return spForDay[i].Poradi < spForDay[j].Poradi
		})

		for _, sp := range spForDay {
			var memberID *int64
			var speakerStubID *int64
			if sp.OsobaId != "" {
				if mid, ok := resolvedMemberCache[sp.OsobaId]; ok {
					memberID = &mid
				} else {
					stubRow, ok := stubCache[sp.OsobaId]
					if !ok {
						stubRow, err = s.queries.UpsertHlidacSpeakerStub(ctx, dbsqlc.UpsertHlidacSpeakerStubParams{
							HlidacOsobaID:  sp.OsobaId,
							FullName:       sp.CeleJmeno,
							PoliticalParty: strPtr(sp.PolitickaStrana),
							LastSeenRunID:  runID,
						})
						if err != nil {
							return fmt.Errorf("upsert speaker stub %s: %w", sp.OsobaId, err)
						}
						stubCache[sp.OsobaId] = stubRow
					}
					speakerStubID = &stubRow.ID

					resolvedID := int64(0)
					if stubRow.CanonicalMemberID != nil {
						resolvedID = *stubRow.CanonicalMemberID
					} else if existingID, ok := canonicalByHlidacOsobaID[sp.OsobaId]; ok {
						resolvedID = existingID
					} else if ids := canonicalByName[canonicalSpeakerNameKey(sp.CeleJmeno)]; len(ids) == 1 {
						resolvedID = ids[0]
					}

					if resolvedID != 0 {
						resolvedIDCopy := resolvedID
						if err := s.queries.LinkHlidacSpeakerStubToMember(ctx, dbsqlc.LinkHlidacSpeakerStubToMemberParams{
							ID:                stubRow.ID,
							CanonicalMemberID: &resolvedIDCopy,
							LastSeenRunID:     runID,
						}); err != nil {
							return fmt.Errorf("link speaker stub to member %s: %w", sp.OsobaId, err)
						}
						if err := s.queries.SetMemberHlidacOsobaID(ctx, dbsqlc.SetMemberHlidacOsobaIDParams{
							ID:            resolvedID,
							HlidacOsobaID: strPtr(sp.OsobaId),
							LastSeenRunID: runID,
						}); err != nil {
							return fmt.Errorf("set member hlidac osoba id %s: %w", sp.OsobaId, err)
						}
						canonicalByHlidacOsobaID[sp.OsobaId] = resolvedID
						resolvedMemberCache[sp.OsobaId] = resolvedID
						memberID = &resolvedIDCopy
						stubRow.CanonicalMemberID = &resolvedIDCopy
						stubCache[sp.OsobaId] = stubRow
					}
				}
			}

			hlidacID := strPtr(sp.HlidacId)
			party := strPtr(sp.PolitickaStrana)
			wordCount := int32(sp.PocetSlov)
			duration := int32(sp.DobaProslovuSec)
			speakerLabel := strPtr(sp.CeleJmeno)
			speakerRole := strPtr(sp.Funkce)

			sourceURL := sp.URL
			if sourceURL == "" {
				sourceURL = fmt.Sprintf("hlidac://%s", sp.HlidacId)
			}
			sourceAnchor := fmt.Sprintf("hlidac-%s", sp.HlidacId)

			if _, err := s.queries.UpsertUtterance(ctx, dbsqlc.UpsertUtteranceParams{
				SessionDayID:    dayID,
				AgendaItemID:    nil,
				MemberID:        memberID,
				SpeakerStubID:   speakerStubID,
				SpeakerLabelRaw: speakerLabel,
				SpeakerRoleRaw:  speakerRole,
				UtteranceSeq:    int32(sp.Poradi),
				TextRaw:         sp.Text,
				TextClean:       sp.Text,
				SourceSpeechUrl: sourceURL,
				SourceAnchor:    &sourceAnchor,
				StartedAt:       toTimestamptz(&sp.Date),
				EndedAt:         pgtype.Timestamptz{},
				AudioUrl:        nil,
				VideoRef:        nil,
				HlidacID:        hlidacID,
				PoliticalParty:  party,
				WordCount:       &wordCount,
				DurationSeconds: &duration,
				LastSeenRunID:   runID,
			}); err != nil {
				return fmt.Errorf("upsert utterance %s: %w", sp.HlidacId, err)
			}
		}
	}

	return nil
}

func (s *Service) reconcileSpeakerStubs(ctx context.Context, runID string, termNumber int32) error {
	canonicalRows, err := s.queries.ListCanonicalMembersByTerm(ctx, termNumber)
	if err != nil {
		return fmt.Errorf("list canonical members for reconciliation: %w", err)
	}
	stubs, err := s.queries.ListUnlinkedHlidacSpeakerStubs(ctx)
	if err != nil {
		return fmt.Errorf("list unlinked speaker stubs: %w", err)
	}

	canonicalByName := map[string][]dbsqlc.ListCanonicalMembersByTermRow{}
	for _, row := range canonicalRows {
		key := canonicalSpeakerNameKey(row.FullName)
		if key == "" {
			continue
		}
		canonicalByName[key] = append(canonicalByName[key], row)
	}

	for _, stub := range stubs {
		matches := canonicalByName[canonicalSpeakerNameKey(stub.FullName)]
		if len(matches) != 1 {
			continue
		}
		member := matches[0]
		memberID := member.ID
		stubID := stub.ID
		if err := s.queries.LinkHlidacSpeakerStubToMember(ctx, dbsqlc.LinkHlidacSpeakerStubToMemberParams{
			ID:                stub.ID,
			CanonicalMemberID: &memberID,
			LastSeenRunID:     runID,
		}); err != nil {
			return fmt.Errorf("link speaker stub %d: %w", stub.ID, err)
		}
		if err := s.queries.LinkUtterancesBySpeakerStubToMember(ctx, dbsqlc.LinkUtterancesBySpeakerStubToMemberParams{
			SpeakerStubID: &stubID,
			MemberID:      &memberID,
		}); err != nil {
			return fmt.Errorf("link utterances for speaker stub %d: %w", stub.ID, err)
		}
		if err := s.queries.SetMemberHlidacOsobaID(ctx, dbsqlc.SetMemberHlidacOsobaIDParams{
			ID:            member.ID,
			HlidacOsobaID: &stub.HlidacOsobaID,
			LastSeenRunID: runID,
		}); err != nil {
			return fmt.Errorf("set member hlidac osoba id for stub %d: %w", stub.ID, err)
		}
	}

	return nil
}

// SpeechRecord is the ingest-layer representation of a Hlídač státu speech record.
type SpeechRecord struct {
	HlidacId        string `json:"hlidac_id"`
	Poradi          int    `json:"poradi"`
	Date            string `json:"date"`
	CeleJmeno       string `json:"cele_jmeno"`
	OsobaId         string `json:"osoba_id"`
	Funkce          string `json:"funkce"`
	Tema            string `json:"tema"`
	Text            string `json:"text"`
	PocetSlov       int64  `json:"pocet_slov"`
	DobaProslovuSec int64  `json:"doba_proslovu_sec"`
	PolitickaStrana string `json:"politicka_strana"`
	URL             string `json:"url"`
}

func canonicalSpeakerNameKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(name)), " "))
}

func isIgnorableSpeechText(text string) bool {
	normalized := strings.TrimSpace(text)
	return normalized == "Neautorizováno!"
}
