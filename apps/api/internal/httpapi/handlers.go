package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jakubdolezal/nku-26/gen"
	"github.com/jakubdolezal/nku-26/internal/config"
	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
	"github.com/jakubdolezal/nku-26/internal/hlidac"
	wfinternal "github.com/jakubdolezal/nku-26/internal/workflow"
	openapi_types "github.com/oapi-codegen/runtime/types"
	enumspb "go.temporal.io/api/enums/v1"
	workflowservice "go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Handler struct {
	cfg      config.Config
	db       Pinger
	queries  *dbsqlc.Queries
	temporal client.Client
	hlidac   *hlidac.Client
}

func New(cfg config.Config, db Pinger, queries *dbsqlc.Queries, temporal client.Client) *Handler {
	var hc *hlidac.Client
	if cfg.HlidacAPIKey != "" {
		hc = hlidac.NewClient(cfg.HlidacAPIURL, cfg.HlidacAPIKey)
	}
	return &Handler{
		cfg:      cfg,
		db:       db,
		queries:  queries,
		temporal: temporal,
		hlidac:   hc,
	}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Mount("/", gen.HandlerFromMux(h, chi.NewRouter()))
	return r
}

// --- Health ---

func (h *Handler) GetHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, gen.HealthResponse{Status: "ok"})
}

func (h *Handler) GetReadyz(w http.ResponseWriter, _ *http.Request) {
	checks := map[string]string{"db": "ok", "temporal": "ok"}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := h.db.Ping(ctx); err != nil {
		checks["db"] = err.Error()
	}
	if _, err := h.temporal.CheckHealth(ctx, nil); err != nil {
		checks["temporal"] = err.Error()
	} else if _, err := h.temporal.WorkflowService().DescribeNamespace(ctx, &workflowservice.DescribeNamespaceRequest{Namespace: h.cfg.TemporalNamespace}); err != nil {
		checks["temporal"] = err.Error()
	}

	code := http.StatusOK
	status := "ready"
	for _, v := range checks {
		if v != "ok" {
			code = http.StatusServiceUnavailable
			status = "not_ready"
			break
		}
	}

	writeJSON(w, code, gen.ReadyResponse{Status: status, Checks: checks})
}

func (h *Handler) GetV1Config(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, gen.ApiConfigResponse{ReadOnly: h.cfg.ReadOnly})
}

// --- Sessions ---

func (h *Handler) GetV1Sessions(w http.ResponseWriter, r *http.Request, params gen.GetV1SessionsParams) {
	limit, offset := defaultPagination(params.Limit, params.Offset, 20)
	rows, err := h.queries.ListSessions(r.Context(), dbsqlc.ListSessionsParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		http.Error(w, "failed to list sessions", http.StatusInternalServerError)
		return
	}
	items := make([]gen.SessionItem, 0, len(rows))
	for _, s := range rows {
		item := gen.SessionItem{
			TermNumber:    int(s.TermNumber),
			SessionNumber: int(s.SessionNumber),
			Status:        s.Status,
			SourceUrl:     s.SourceUrl,
		}
		if s.StartedAt.Valid {
			t := s.StartedAt.Time
			item.StartedAt = &t
		}
		if s.EndedAt.Valid {
			t := s.EndedAt.Time
			item.EndedAt = &t
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, gen.SessionListResponse{Sessions: items})
}

func (h *Handler) GetV1SessionsSessionNumberDays(w http.ResponseWriter, r *http.Request, sessionNumber int) {
	rows, err := h.queries.GetSessionDays(r.Context(), dbsqlc.GetSessionDaysParams{
		TermNumber:    defaultTerm,
		SessionNumber: int32(sessionNumber),
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	days := make([]gen.SessionDay, 0, len(rows))
	for _, d := range rows {
		day := gen.SessionDay{
			DayOrder:  int(d.DayOrder),
			SourceUrl: d.SourceUrl,
		}
		if d.DayDate.Valid {
			day.DayDate = openapi_types.Date{Time: d.DayDate.Time}
		}
		days = append(days, day)
	}
	writeJSON(w, http.StatusOK, gen.SessionDaysResponse{Days: days})
}

func (h *Handler) GetV1SessionsSessionNumberUtterances(w http.ResponseWriter, r *http.Request, sessionNumber int, params gen.GetV1SessionsSessionNumberUtterancesParams) {
	_, err := h.queries.GetSessionByTermAndNumber(r.Context(), dbsqlc.GetSessionByTermAndNumberParams{
		TermNumber:    defaultTerm,
		SessionNumber: int32(sessionNumber),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "failed to load session", http.StatusInternalServerError)
		return
	}

	limit, offset := defaultPagination(params.Limit, params.Offset, 10000)
	rows, err := h.queries.GetUtterancesBySession(r.Context(), dbsqlc.GetUtterancesBySessionParams{
		TermNumber:    defaultTerm,
		SessionNumber: int32(sessionNumber),
		Limit:         int32(limit),
		Offset:        int32(offset),
	})
	if err != nil {
		http.Error(w, "failed to load utterances", http.StatusInternalServerError)
		return
	}

	utterances := make([]gen.SessionUtteranceItem, 0, len(rows))
	daySeen := make(map[int32]struct{}, len(rows))
	for _, row := range rows {
		if isHiddenTranscriptText(row.TextClean) {
			continue
		}
		utterances = append(utterances, gen.SessionUtteranceItem{
			Id:              row.ID,
			UtteranceSeq:    int(row.UtteranceSeq),
			DayOrder:        int(row.DayOrder),
			Text:            row.TextClean,
			SourceSpeechUrl: row.SourceSpeechUrl,
			SpeakerLabel:    ptrOrNil(row.SpeakerLabelRaw),
			SpeakerRole:     row.SpeakerRoleRaw,
			MemberName:      ptrOrNil(row.MemberName),
			MemberParty:     row.PoliticalParty,
			AgendaTitle:     row.AgendaTitle,
		})
		daySeen[row.DayOrder] = struct{}{}
	}

	completeness := gen.SessionCompleteness{
		HasIngestRun: false,
		Status:       "missing",
		PagesTotal:   0,
		PagesFailed:  0,
	}

	run, err := h.queries.GetLatestIngestRunBySession(r.Context(), dbsqlc.GetLatestIngestRunBySessionParams{
		TargetTerm:          defaultTerm,
		TargetSessionNumber: int32(sessionNumber),
	})
	if err == nil {
		completeness.HasIngestRun = true
		completeness.Status = run.Status
		completeness.PagesTotal = run.PagesTotal
		completeness.PagesFailed = run.PagesFailed
		completeness.ParserVersion = &run.ParserVersion
		completeness.SourceRootUrl = &run.SourceRootUrl
		if run.Error != nil {
			completeness.Error = run.Error
		}
		if run.StartedAt.Valid {
			t := run.StartedAt.Time
			completeness.StartedAt = &t
		}
		if run.FinishedAt.Valid {
			t := run.FinishedAt.Time
			completeness.FinishedAt = &t
		}

		if run.Status == "running" || run.Status == "queued" {
			workflowID := wfinternal.IngestSessionWorkflowIDKey + run.ID
			desc, descErr := h.temporal.DescribeWorkflowExecution(r.Context(), workflowID, "")
			if descErr == nil && desc.WorkflowExecutionInfo != nil {
				switch desc.WorkflowExecutionInfo.Status {
				case enumspb.WORKFLOW_EXECUTION_STATUS_TERMINATED,
					enumspb.WORKFLOW_EXECUTION_STATUS_CANCELED:
					completeness.Status = "terminated"
				case enumspb.WORKFLOW_EXECUTION_STATUS_TIMED_OUT:
					completeness.Status = "failed"
				}
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "failed to load ingest status", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, gen.SessionUtterancesResponse{
		TermNumber:     int(defaultTerm),
		SessionNumber:  sessionNumber,
		UtteranceCount: len(utterances),
		DayCount:       len(daySeen),
		Completeness:   completeness,
		Utterances:     utterances,
	})
}

func (h *Handler) GetV1SessionsSessionNumberSummary(w http.ResponseWriter, r *http.Request, sessionNumber int, params gen.GetV1SessionsSessionNumberSummaryParams) {
	session, err := h.queries.GetSessionByTermAndNumber(r.Context(), dbsqlc.GetSessionByTermAndNumberParams{
		TermNumber:    defaultTerm,
		SessionNumber: int32(sessionNumber),
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}

	summaryType := string(params.Type)
	var summary dbsqlc.Summary
	if params.Version != nil {
		summary, err = h.queries.GetSummaryBySessionTypeVersion(r.Context(), dbsqlc.GetSummaryBySessionTypeVersionParams{
			SessionID:   session.ID,
			SummaryType: summaryType,
			Language:    "cs",
			Version:     int32(*params.Version),
		})
	} else {
		summary, err = h.queries.GetSummaryLatestBySessionAndType(r.Context(), dbsqlc.GetSummaryLatestBySessionAndTypeParams{
			SessionID:   session.ID,
			SummaryType: summaryType,
			Language:    "cs",
		})
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "failed to load summary", http.StatusInternalServerError)
		return
	}

	var contentJSON map[string]any
	if len(summary.ContentJson) > 0 {
		_ = json.Unmarshal(summary.ContentJson, &contentJSON)
	}

	// Fetch summary sources (utterance + web references)
	sourceRows, err := h.queries.GetSummarySourcesBySummaryID(r.Context(), summary.ID)
	if err != nil {
		sourceRows = nil // non-fatal: return summary without sources
	}
	var sources []gen.SummarySourceItem
	for _, s := range sourceRows {
		item := gen.SummarySourceItem{
			SourceType: s.SourceType,
			SourceId:   s.SourceID,
		}
		if len(s.SourceContext) > 0 {
			var ctx map[string]any
			if json.Unmarshal(s.SourceContext, &ctx) == nil {
				item.SourceContext = &ctx
			}
		}
		sources = append(sources, item)
	}

	writeJSON(w, http.StatusOK, gen.SummaryResponse{
		SessionNumber:   sessionNumber,
		Type:            gen.SummaryResponseType(summary.SummaryType),
		Language:        gen.Cs,
		Version:         int(summary.Version),
		ContentMarkdown: summary.ContentMarkdown,
		ContentJson:     &contentJSON,
		Sources:         &sources,
	})
}

// --- Votes ---

func (h *Handler) GetV1SessionsSessionNumberVotes(w http.ResponseWriter, r *http.Request, sessionNumber int) {
	rows, err := h.queries.GetVotesBySession(r.Context(), dbsqlc.GetVotesBySessionParams{
		TermNumber:    defaultTerm,
		SessionNumber: int32(sessionNumber),
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	votes := make([]gen.VoteItem, 0, len(rows))
	for _, v := range rows {
		item := gen.VoteItem{
			Id:           v.ID,
			VoteNumber:   int(v.VoteNumberInSession),
			Title:        v.Title,
			AgendaTitle:  v.AgendaTitle,
			ResultLabel:  v.ResultLabel,
			ResultPassed: v.ResultPassed,
			YesCount:     int32PtrToIntPtr(v.YesCount),
			NoCount:      int32PtrToIntPtr(v.NoCount),
			AbstainCount: int32PtrToIntPtr(v.AbstainCount),
		}
		if v.VotedAt.Valid {
			t := v.VotedAt.Time
			item.VotedAt = &t
		}
		votes = append(votes, item)
	}
	writeJSON(w, http.StatusOK, gen.VoteListResponse{Votes: votes})
}

func (h *Handler) GetV1VotesVoteId(w http.ResponseWriter, r *http.Request, voteId int64) {
	v, err := h.queries.GetVoteDetail(r.Context(), voteId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "failed to load vote", http.StatusInternalServerError)
		return
	}

	ballotRows, err := h.queries.GetVoteBallots(r.Context(), voteId)
	if err != nil {
		http.Error(w, "failed to load ballots", http.StatusInternalServerError)
		return
	}
	ballots := make([]gen.BallotItem, 0, len(ballotRows))
	for _, b := range ballotRows {
		ballots = append(ballots, gen.BallotItem{
			MemberId:    b.MemberID,
			MemberName:  b.MemberName,
			BallotCode:  b.BallotCode,
			BallotLabel: b.BallotLabel,
			ClubName:    b.ClubNameAtVote,
		})
	}

	partyRows, err := h.queries.GetVotePartyBreakdown(r.Context(), voteId)
	if err != nil {
		http.Error(w, "failed to load party breakdown", http.StatusInternalServerError)
		return
	}
	breakdown := make([]gen.PartyVoteBreakdown, 0, len(partyRows))
	for _, p := range partyRows {
		party := ""
		if p.Party != nil {
			party = *p.Party
		}
		breakdown = append(breakdown, gen.PartyVoteBreakdown{
			Party:      party,
			BallotCode: p.BallotCode,
			Count:      int(p.Count),
		})
	}

	resp := gen.VoteDetailResponse{
		Id:             v.ID,
		VoteNumber:     int(v.VoteNumberInSession),
		Title:          v.Title,
		AgendaTitle:    v.AgendaTitle,
		ResultLabel:    v.ResultLabel,
		ResultPassed:   v.ResultPassed,
		PresentCount:   int32PtrToIntPtr(v.PresentCount),
		NeededCount:    int32PtrToIntPtr(v.NeededCount),
		YesCount:       int32PtrToIntPtr(v.YesCount),
		NoCount:        int32PtrToIntPtr(v.NoCount),
		AbstainCount:   int32PtrToIntPtr(v.AbstainCount),
		ExcusedCount:   int32PtrToIntPtr(v.ExcusedCount),
		NotLoggedCount: int32PtrToIntPtr(v.NotLoggedCount),
		Ballots:        ballots,
		PartyBreakdown: breakdown,
	}
	if v.VotedAt.Valid {
		t := v.VotedAt.Time
		resp.VotedAt = &t
	}
	writeJSON(w, http.StatusOK, resp)
}

// --- Members ---

func (h *Handler) GetV1Members(w http.ResponseWriter, r *http.Request, params gen.GetV1MembersParams) {
	limit, offset := defaultPagination(params.Limit, params.Offset, 50)

	var items []gen.MemberItem
	if params.Party != nil && *params.Party != "" {
		rows, err := h.queries.ListMembersByParty(r.Context(), dbsqlc.ListMembersByPartyParams{
			CandidateParty: params.Party,
			Limit:          int32(limit),
			Offset:         int32(offset),
		})
		if err != nil {
			http.Error(w, "failed to list members", http.StatusInternalServerError)
			return
		}
		items = make([]gen.MemberItem, 0, len(rows))
		for _, m := range rows {
			items = append(items, gen.MemberItem{
				Id:              m.ID,
				PspPersonId:     int(m.PspPersonID),
				FullName:        m.FullName,
				TitlesPrefix:    m.TitlesPrefix,
				TitlesSuffix:    m.TitlesSuffix,
				ElectoralRegion: m.ElectoralRegion,
				CandidateParty:  m.CandidateParty,
				ProfileUrl:      m.ProfileUrl,
			})
		}
	} else {
		rows, err := h.queries.ListMembers(r.Context(), dbsqlc.ListMembersParams{
			Limit:  int32(limit),
			Offset: int32(offset),
		})
		if err != nil {
			http.Error(w, "failed to list members", http.StatusInternalServerError)
			return
		}
		items = make([]gen.MemberItem, 0, len(rows))
		for _, m := range rows {
			items = append(items, gen.MemberItem{
				Id:              m.ID,
				PspPersonId:     int(m.PspPersonID),
				FullName:        m.FullName,
				TitlesPrefix:    m.TitlesPrefix,
				TitlesSuffix:    m.TitlesSuffix,
				ElectoralRegion: m.ElectoralRegion,
				CandidateParty:  m.CandidateParty,
				ProfileUrl:      m.ProfileUrl,
			})
		}
	}
	writeJSON(w, http.StatusOK, gen.MemberListResponse{Members: items})
}

func (h *Handler) GetV1MembersSeats(w http.ResponseWriter, r *http.Request, params gen.GetV1MembersSeatsParams) {
	termNumber := defaultTerm
	if params.TermNumber != nil && *params.TermNumber > 0 {
		termNumber = int32(*params.TermNumber)
	}

	rows, err := h.queries.ListMemberSeatsByTerm(r.Context(), termNumber)
	if err != nil {
		http.Error(w, "failed to load seat map", http.StatusInternalServerError)
		return
	}

	items := make([]gen.MemberSeatItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, gen.MemberSeatItem{
			Id:              row.ID,
			PspPersonId:     int(row.PspPersonID),
			FullName:        row.FullName,
			TitlesPrefix:    row.TitlesPrefix,
			TitlesSuffix:    row.TitlesSuffix,
			ElectoralRegion: row.ElectoralRegion,
			CandidateParty:  row.CandidateParty,
			ClubName:        ptrOrNil(row.ClubName),
			SeatNumber:      int32PtrToIntPtr(row.SeatNumber),
			ProfileUrl:      row.ProfileUrl,
		})
	}

	writeJSON(w, http.StatusOK, gen.MemberSeatMapResponse{
		TermNumber: int(termNumber),
		Members:    items,
	})
}

func (h *Handler) GetV1OpenDataPoslanci(w http.ResponseWriter, r *http.Request, params gen.GetV1OpenDataPoslanciParams) {
	termNumber := defaultTerm
	if params.TermNumber != nil && *params.TermNumber > 0 {
		termNumber = int32(*params.TermNumber)
	}

	rows, err := h.queries.ListOpenDataMembersByTerm(r.Context(), termNumber)
	if err != nil {
		http.Error(w, "failed to load members", http.StatusInternalServerError)
		return
	}

	membershipRows, err := h.queries.ListCurrentMemberOrganizationMembershipsByTerm(r.Context(), &termNumber)
	if err != nil {
		http.Error(w, "failed to load organization memberships", http.StatusInternalServerError)
		return
	}

	functionRows, err := h.queries.ListCurrentMemberOrganizationFunctionsByTerm(r.Context(), &termNumber)
	if err != nil {
		http.Error(w, "failed to load organization functions", http.StatusInternalServerError)
		return
	}

	type memberCollections struct {
		roles       map[string]struct{}
		committees  map[string]struct{}
		commissions map[string]struct{}
		delegations map[string]struct{}
	}

	collectionsByMember := make(map[int64]*memberCollections, len(rows))
	ensureCollections := func(memberID int64) *memberCollections {
		if existing, ok := collectionsByMember[memberID]; ok {
			return existing
		}
		created := &memberCollections{
			roles:       map[string]struct{}{"poslanec": {}},
			committees:  map[string]struct{}{},
			commissions: map[string]struct{}{},
			delegations: map[string]struct{}{},
		}
		collectionsByMember[memberID] = created
		return created
	}

	for _, row := range membershipRows {
		bucket := ensureCollections(row.MemberID)
		switch classifyOrganizationType(row.OrgType) {
		case "committee":
			bucket.committees[row.OrgName] = struct{}{}
		case "commission":
			bucket.commissions[row.OrgName] = struct{}{}
		case "delegation":
			bucket.delegations[row.OrgName] = struct{}{}
		}
	}

	for _, row := range functionRows {
		bucket := ensureCollections(row.MemberID)
		if role := normalizeRoleLabel(row.OrgType, row.FunctionName, row.GeneralFunctionKey); role != "" {
			bucket.roles[role] = struct{}{}
		}
	}

	parties := make(map[string][]gen.OpenDataDeputy)
	partyLabels := make(map[string]string)
	for _, row := range rows {
		bucket := ensureCollections(row.ID)
		partyName := canonicalPartyName(strings.TrimSpace(row.PublicPartyName))
		if partyName == "" {
			partyName = canonicalPartyName(nonEmptyString(row.CandidateParty, "Nezařazení"))
		}

		firstName, surname := splitDisplayName(row.FullName)
		deputy := gen.OpenDataDeputy{
			Jmeno:     firstName,
			Prijmeni:  surname,
			MistoVPsp: seatNumberString(row.SeatNumber),
			FotoUrl:   pspPhotoURL(termNumber, row.PspPersonID),
			Kraj:      row.ElectoralRegion,
			Role:      sortedKeys(bucket.roles),
			Vybory:    sortedKeys(bucket.committees),
			Komise:    sortedKeys(bucket.commissions),
			Delegace:  sortedKeys(bucket.delegations),
		}
		parties[partyName] = append(parties[partyName], deputy)
		partyLabels[partyName] = partyAbbreviation(partyName)
	}

	partyNames := make([]string, 0, len(parties))
	for name := range parties {
		partyNames = append(partyNames, name)
	}
	sort.Strings(partyNames)

	responseParties := make([]gen.OpenDataParty, 0, len(partyNames))
	for _, name := range partyNames {
		members := parties[name]
		sort.SliceStable(members, func(i, j int) bool {
			seatI := parseSeatNumber(members[i].MistoVPsp)
			seatJ := parseSeatNumber(members[j].MistoVPsp)
			if seatI != seatJ {
				return seatI < seatJ
			}
			if members[i].Prijmeni != members[j].Prijmeni {
				return members[i].Prijmeni < members[j].Prijmeni
			}
			return members[i].Jmeno < members[j].Jmeno
		})
		responseParties = append(responseParties, gen.OpenDataParty{
			Nazev:    name,
			Zkratka:  partyLabels[name],
			Poslanci: members,
		})
	}

	writeJSON(w, http.StatusOK, gen.OpenDataPoslanciResponse{Strany: responseParties})
}

func (h *Handler) GetV1OpenDataJednani(w http.ResponseWriter, r *http.Request, params gen.GetV1OpenDataJednaniParams) {
	termNumber := defaultTerm
	if params.TermNumber != nil && *params.TermNumber > 0 {
		termNumber = int32(*params.TermNumber)
	}

	sessionNumbers := make([]int32, 0, 8)
	if params.SessionNumber != nil && *params.SessionNumber > 0 {
		sessionNumbers = append(sessionNumbers, int32(*params.SessionNumber))
	} else {
		rows, err := h.queries.ListSessions(r.Context(), dbsqlc.ListSessionsParams{Limit: 500, Offset: 0})
		if err != nil {
			http.Error(w, "failed to load sessions", http.StatusInternalServerError)
			return
		}
		for _, row := range rows {
			if row.TermNumber == termNumber {
				sessionNumbers = append(sessionNumbers, row.SessionNumber)
			}
		}
	}

	items := make([]gen.OpenDataSession, 0, len(sessionNumbers))
	for _, sessionNumber := range sessionNumbers {
		item, err := h.buildOpenDataSession(r.Context(), termNumber, sessionNumber)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			http.Error(w, "failed to build open data session", http.StatusInternalServerError)
			return
		}
		items = append(items, item)
	}

	writeJSON(w, http.StatusOK, gen.OpenDataJednaniResponse{Jednani: items})
}

func (h *Handler) buildOpenDataSession(ctx context.Context, termNumber, sessionNumber int32) (gen.OpenDataSession, error) {
	session, err := h.queries.GetSessionByTermAndNumber(ctx, dbsqlc.GetSessionByTermAndNumberParams{
		TermNumber:    termNumber,
		SessionNumber: sessionNumber,
	})
	if err != nil {
		return gen.OpenDataSession{}, err
	}

	days, err := h.queries.GetSessionDays(ctx, dbsqlc.GetSessionDaysParams{
		TermNumber:    termNumber,
		SessionNumber: sessionNumber,
	})
	if err != nil {
		return gen.OpenDataSession{}, err
	}

	utterances, err := h.queries.GetAllUtterancesForSession(ctx, dbsqlc.GetAllUtterancesForSessionParams{
		TermNumber:    termNumber,
		SessionNumber: sessionNumber,
	})
	if err != nil {
		return gen.OpenDataSession{}, err
	}

	votes, err := h.queries.GetVotesBySession(ctx, dbsqlc.GetVotesBySessionParams{
		TermNumber:    termNumber,
		SessionNumber: sessionNumber,
	})
	if err != nil {
		return gen.OpenDataSession{}, err
	}

	firstDate := ""
	if len(days) > 0 && days[0].DayDate.Valid {
		firstDate = formatOpenDataDate(days[0].DayDate.Time)
	}

	var startTime string
	var endTime string
	if session.StartedAt.Valid {
		startTime = session.StartedAt.Time.Format("15:04")
	}
	if session.EndedAt.Valid {
		endTime = session.EndedAt.Time.Format("15:04")
	}
	uniqueTimes := map[string]struct{}{}
	for _, utterance := range utterances {
		if !utterance.StartedAt.Valid {
			continue
		}
		formatted := utterance.StartedAt.Time.Format("15:04")
		uniqueTimes[formatted] = struct{}{}
		if startTime == "" || (!session.StartedAt.Valid && formatted < startTime) {
			startTime = formatted
		}
		if endTime == "" || (!session.EndedAt.Valid && formatted > endTime) {
			endTime = formatted
		}
	}
	if startTime == "" {
		startTime = deriveSessionTime(session.SourceUrl, true)
	}
	if endTime == "" {
		endTime = deriveSessionTime(session.SourceUrl, false)
	}
	if !session.StartedAt.Valid && !session.EndedAt.Valid && len(uniqueTimes) <= 1 {
		startTime = ""
		endTime = ""
	}

	predseda := ""
	if len(utterances) > 0 {
		predseda = cleanPersonName(nonEmptyStringValue(utterances[0].MemberName, utterances[0].SpeakerLabelRaw))
	}

	type agendaBucket struct {
		number   int
		title    string
		speakers []gen.OpenDataSpeaker
		order    int
	}
	bucketsByKey := map[string]*agendaBucket{}
	bucketOrder := make([]string, 0, 8)
	lastAgendaNumber := 0
	lastAgendaTitle := ""
	for idx, utterance := range utterances {
		agendaNumber := 0
		agendaTitle := "Zahájení schůze"
		if utterance.AgendaNumber != nil {
			agendaNumber = int(*utterance.AgendaNumber)
			lastAgendaNumber = agendaNumber
		}
		if utterance.AgendaTitle != nil && strings.TrimSpace(*utterance.AgendaTitle) != "" {
			agendaTitle = strings.TrimSpace(*utterance.AgendaTitle)
			lastAgendaTitle = agendaTitle
		} else if lastAgendaTitle != "" {
			agendaNumber = lastAgendaNumber
			agendaTitle = lastAgendaTitle
		} else if idx > 0 {
			agendaTitle = "Průběh schůze"
		}
		key := fmt.Sprintf("%d|%s", agendaNumber, agendaTitle)
		bucket, ok := bucketsByKey[key]
		if !ok {
			bucket = &agendaBucket{number: agendaNumber, title: agendaTitle, order: idx}
			bucketsByKey[key] = bucket
			bucketOrder = append(bucketOrder, key)
		}
		party := canonicalPartyName(strings.TrimSpace(nonEmptyOrPtr(utterance.MemberParty, nil)))
		if party == "Nezařazení" && utterance.MemberParty == nil {
			party = ""
		}
		bucket.speakers = append(bucket.speakers, gen.OpenDataSpeaker{
			Jmeno:        cleanPersonName(nonEmptyStringValue(utterance.MemberName, utterance.SpeakerLabelRaw)),
			Strana:       party,
			DelkaProjevu: int32PtrToIntPtr(utterance.DurationSeconds),
			Prepis:       cleanOpenDataTranscript(utterance.TextClean),
		})
	}
	body := make([]gen.OpenDataAgendaItem, 0, len(bucketOrder))
	for _, key := range bucketOrder {
		bucket := bucketsByKey[key]
		body = append(body, gen.OpenDataAgendaItem{CisloBodu: bucket.number, Nazev: bucket.title, Recnici: bucket.speakers})
	}

	openVotes := make([]gen.OpenDataVote, 0, len(votes))
	for _, vote := range votes {
		agendaNumber := 0
		if vote.AgendaNumber != nil {
			agendaNumber = int(*vote.AgendaNumber)
		}
		present := int32PtrValue(vote.PresentCount)
		yes := int32PtrValue(vote.YesCount)
		no := int32PtrValue(vote.NoCount)
		abstain := int32PtrValue(vote.AbstainCount)
		nehlasovalo := present - yes - no - abstain
		if nehlasovalo < 0 {
			nehlasovalo = 0
		}
		openVotes = append(openVotes, gen.OpenDataVote{
			CisloHlasovani: int(vote.VoteNumberInSession),
			CisloBodu:      agendaNumber,
			Nazev:          vote.Title,
			Pro:            yes,
			Proti:          no,
			ZdrzelSe:       abstain,
			Nehlasovalo:    nehlasovalo,
			Vysledek:       normalizeVoteResult(vote.ResultLabel, vote.ResultPassed),
		})
	}

	return gen.OpenDataSession{
		Id:          fmt.Sprintf("%03d", sessionNumber),
		Datum:       firstDate,
		CasZacatku:  startTime,
		CasKonce:    endTime,
		CisloSchuze: int(sessionNumber),
		Predseda:    predseda,
		BodyJednani: body,
		Hlasovani:   openVotes,
		Zaznam: gen.OpenDataRecord{
			AudioUrl: pspAudioURL(termNumber, days),
			ZapisUrl: pspStenprotSessionURL(termNumber, sessionNumber),
		},
	}, nil
}

func (h *Handler) GetV1MembersMemberId(w http.ResponseWriter, r *http.Request, memberId int64) {
	m, err := h.queries.GetMemberByID(r.Context(), memberId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "failed to load member", http.StatusInternalServerError)
		return
	}

	affiliationRows, err := h.queries.GetMemberAffiliations(r.Context(), memberId)
	if err != nil {
		http.Error(w, "failed to load affiliations", http.StatusInternalServerError)
		return
	}
	affiliations := make([]gen.AffiliationItem, 0, len(affiliationRows))
	for _, a := range affiliationRows {
		item := gen.AffiliationItem{
			AffiliationType: a.AffiliationType,
			AffiliationName: a.AffiliationName,
		}
		if a.ValidFrom.Valid {
			d := openapi_types.Date{Time: a.ValidFrom.Time}
			item.ValidFrom = &d
		}
		if a.ValidTo.Valid {
			d := openapi_types.Date{Time: a.ValidTo.Time}
			item.ValidTo = &d
		}
		affiliations = append(affiliations, item)
	}

	resp := gen.MemberDetailResponse{
		Id:              m.ID,
		PspPersonId:     int(m.PspPersonID),
		FullName:        m.FullName,
		TitlesPrefix:    m.TitlesPrefix,
		TitlesSuffix:    m.TitlesSuffix,
		ElectoralRegion: m.ElectoralRegion,
		CandidateParty:  m.CandidateParty,
		ProfileUrl:      m.ProfileUrl,
		Affiliations:    affiliations,
	}
	if m.BirthDate.Valid {
		d := openapi_types.Date{Time: m.BirthDate.Time}
		resp.BirthDate = &d
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) PostV1MembersScrape(w http.ResponseWriter, r *http.Request) {
	if !h.requireWritable(w) {
		return
	}

	var req gen.CreateMemberScrapeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.TermNumber <= 0 {
		http.Error(w, "term_number is required", http.StatusBadRequest)
		return
	}

	sourceRootURL := pspStenprotSourceRootURL(int32(req.TermNumber))
	if req.SourceRootUrl != nil && strings.TrimSpace(*req.SourceRootUrl) != "" {
		sourceRootURL = strings.TrimSpace(*req.SourceRootUrl)
	}

	runID := fmt.Sprintf("member-scrape.%s", time.Now().UTC().Format("20060102150405.000000000"))
	if err := h.queries.CreateIngestRun(r.Context(), dbsqlc.CreateIngestRunParams{
		ID:                  runID,
		TargetTerm:          int32(req.TermNumber),
		TargetSessionNumber: 0,
		SourceRootUrl:       sourceRootURL,
		ParserVersion:       "psp-member-scrape-v1",
	}); err != nil {
		http.Error(w, "failed to create scrape run", http.StatusInternalServerError)
		return
	}

	workflowID := wfinternal.IngestSessionWorkflowIDKey + runID
	_, err := h.temporal.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{
		ID:        workflowID,
		TaskQueue: wfinternal.IngestTaskQueue,
	}, wfinternal.MemberScrapeWorkflow, wfinternal.MemberScrapeWorkflowInput{
		RunID:      runID,
		TermNumber: int32(req.TermNumber),
	})
	if err != nil {
		_ = h.queries.MarkIngestRunFailed(r.Context(), dbsqlc.MarkIngestRunFailedParams{
			ID:    runID,
			Error: ptrOrNil("failed to start temporal workflow: " + err.Error()),
		})
		http.Error(w, "failed to start member scrape workflow", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusAccepted, gen.CreateMemberScrapeResponse{
		RunId:         runID,
		Status:        "queued",
		WorkflowId:    workflowID,
		TermNumber:    int(req.TermNumber),
		SourceRootUrl: sourceRootURL,
		ParserVersion: "psp-member-scrape-v1",
	})
}

// --- Fact Checks ---

func (h *Handler) GetV1SessionsSessionNumberFactChecks(w http.ResponseWriter, r *http.Request, sessionNumber int, params gen.GetV1SessionsSessionNumberFactChecksParams) {
	limit, offset := defaultPagination(params.Limit, params.Offset, 50)
	rows, err := h.queries.GetFactChecksBySession(r.Context(), dbsqlc.GetFactChecksBySessionParams{
		TermNumber:    defaultTerm,
		SessionNumber: int32(sessionNumber),
		Limit:         int32(limit),
		Offset:        int32(offset),
	})
	if err != nil {
		http.Error(w, "failed to list fact checks", http.StatusInternalServerError)
		return
	}
	items := make([]gen.FactCheckItem, 0, len(rows))
	for _, fc := range rows {
		item := gen.FactCheckItem{
			Id:          fc.ID,
			UtteranceId: fc.UtteranceID,
			SpeakerName: fc.SpeakerName,
			ClaimText:   fc.ClaimText,
			Verdict:     gen.FactCheckItemVerdict(fc.Verdict),
			Explanation: fc.Explanation,
			Model:       fc.Model,
		}
		if fc.CreatedAt.Valid {
			item.CreatedAt = fc.CreatedAt.Time
		}
		if len(fc.Sources) > 0 {
			var src map[string]any
			if json.Unmarshal(fc.Sources, &src) == nil {
				item.Sources = &src
			}
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, gen.FactCheckListResponse{FactChecks: items})
}

func (h *Handler) PostV1FactCheck(w http.ResponseWriter, r *http.Request) {
	if !h.requireWritable(w) {
		return
	}

	var req gen.CreateFactCheckRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.TermNumber <= 0 || req.SessionNumber <= 0 {
		http.Error(w, "term_number and session_number are required", http.StatusBadRequest)
		return
	}

	var utteranceID int64
	if req.UtteranceId != nil {
		utteranceID = *req.UtteranceId
	}
	var claimText string
	if req.ClaimText != nil {
		claimText = *req.ClaimText
	}

	workflowID := fmt.Sprintf("factcheck-%d-%d-%d", req.TermNumber, req.SessionNumber, time.Now().UnixMilli())
	_, err := h.temporal.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{
		ID:        workflowID,
		TaskQueue: wfinternal.IngestTaskQueue,
	}, wfinternal.FactCheckWorkflow, wfinternal.FactCheckWorkflowInput{
		TermNumber:    req.TermNumber,
		SessionNumber: req.SessionNumber,
		UtteranceID:   utteranceID,
		ClaimText:     claimText,
	})
	if err != nil {
		http.Error(w, "failed to start fact-check workflow", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusAccepted, gen.CreateFactCheckResponse{
		Status:     "queued",
		WorkflowId: workflowID,
	})
}

// --- Ingest ---

func (h *Handler) PostV1IngestAll(w http.ResponseWriter, r *http.Request) {
	if !h.requireWritable(w) {
		return
	}

	var req gen.CreateIngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Mode != gen.CreateIngestRequestModeFull {
		http.Error(w, "only mode=full is supported", http.StatusBadRequest)
		return
	}
	if req.TermNumber <= 0 {
		http.Error(w, "term_number is required", http.StatusBadRequest)
		return
	}
	if req.Obdobi <= 0 {
		http.Error(w, "obdobi is required", http.StatusBadRequest)
		return
	}
	if h.hlidac == nil {
		http.Error(w, "hlidac API client not configured (set HLIDAC_API_KEY)", http.StatusServiceUnavailable)
		return
	}

	// Discover all session numbers by searching the Hlídač státu API for this obdobi.
	query := fmt.Sprintf("obdobi:%d", req.Obdobi)
	resp, err := h.hlidac.SearchSpeeches(r.Context(), query, 1)
	if err != nil {
		http.Error(w, "failed to search hlidac API: "+err.Error(), http.StatusBadGateway)
		return
	}

	sessionNums := map[int]struct{}{}
	for _, rec := range resp.Results {
		if rec.Schuze > 0 {
			sessionNums[rec.Schuze] = struct{}{}
		}
	}

	// If there are more pages, fetch a few to discover more sessions.
	if resp.Total > len(resp.Results) && len(resp.Results) > 0 {
		totalPages := (resp.Total + len(resp.Results) - 1) / len(resp.Results)
		// Sample a few pages spread across the dataset to find all unique sessions.
		samplePages := []int{totalPages / 4, totalPages / 2, 3 * totalPages / 4, totalPages}
		for _, page := range samplePages {
			if page <= 1 {
				continue
			}
			pageResp, err := h.hlidac.SearchSpeeches(r.Context(), query, page)
			if err != nil {
				continue
			}
			for _, rec := range pageResp.Results {
				if rec.Schuze > 0 {
					sessionNums[rec.Schuze] = struct{}{}
				}
			}
		}
	}

	if len(sessionNums) == 0 {
		http.Error(w, "no sessions found for this obdobi", http.StatusNotFound)
		return
	}

	sorted := make([]int, 0, len(sessionNums))
	for n := range sessionNums {
		sorted = append(sorted, n)
	}
	sort.Ints(sorted)

	var runs []gen.BatchIngestRunItem
	for _, sessionNum := range sorted {
		runID := fmt.Sprintf("%s.s%03d", time.Now().UTC().Format("20060102150405.000000000"), sessionNum)
		sourceRootURL := pspStenprotSourceRootURL(int32(req.TermNumber))

		if err := h.queries.CreateIngestRun(r.Context(), dbsqlc.CreateIngestRunParams{
			ID:                  runID,
			TargetTerm:          int32(req.TermNumber),
			TargetSessionNumber: int32(sessionNum),
			SourceRootUrl:       sourceRootURL,
			ParserVersion:       "psp-ingest-v1",
		}); err != nil {
			runs = append(runs, gen.BatchIngestRunItem{
				SessionNumber: sessionNum,
				IngestRunId:   runID,
				WorkflowId:    "",
				Status:        "error: " + err.Error(),
			})
			continue
		}

		workflowID := wfinternal.IngestSessionWorkflowIDKey + runID
		_, err := h.temporal.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{
			ID:        workflowID,
			TaskQueue: wfinternal.IngestTaskQueue,
		}, wfinternal.IngestSessionWorkflow, wfinternal.IngestSessionWorkflowInput{
			RunID:         runID,
			TermNumber:    int32(req.TermNumber),
			SessionNumber: int32(sessionNum),
			Obdobi:        req.Obdobi,
			SkipVotes:     req.SkipVotes != nil && *req.SkipVotes,
		})
		if err != nil {
			_ = h.queries.MarkIngestRunFailed(r.Context(), dbsqlc.MarkIngestRunFailedParams{
				ID:    runID,
				Error: ptrOrNil("failed to start temporal workflow: " + err.Error()),
			})
			runs = append(runs, gen.BatchIngestRunItem{
				SessionNumber: sessionNum,
				IngestRunId:   runID,
				WorkflowId:    workflowID,
				Status:        "error",
			})
			continue
		}

		runs = append(runs, gen.BatchIngestRunItem{
			SessionNumber: sessionNum,
			IngestRunId:   runID,
			WorkflowId:    workflowID,
			Status:        "queued",
		})
	}

	writeJSON(w, http.StatusAccepted, gen.BatchIngestResponse{Runs: runs})
}

func (h *Handler) PostV1IngestSessionsSessionNumber(w http.ResponseWriter, r *http.Request, sessionNumber int) {
	if !h.requireWritable(w) {
		return
	}

	var req gen.CreateIngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Mode != gen.CreateIngestRequestModeFull {
		http.Error(w, "only mode=full is supported", http.StatusBadRequest)
		return
	}
	if req.TermNumber <= 0 {
		http.Error(w, "term_number is required", http.StatusBadRequest)
		return
	}
	if req.Obdobi <= 0 {
		http.Error(w, "obdobi is required", http.StatusBadRequest)
		return
	}

	runID := time.Now().UTC().Format("20060102150405.000000000")
	sourceRootURL := pspStenprotSourceRootURL(int32(req.TermNumber))

	if err := h.queries.CreateIngestRun(r.Context(), dbsqlc.CreateIngestRunParams{
		ID:                  runID,
		TargetTerm:          int32(req.TermNumber),
		TargetSessionNumber: int32(sessionNumber),
		SourceRootUrl:       sourceRootURL,
		ParserVersion:       "psp-ingest-v1",
	}); err != nil {
		http.Error(w, "failed to create ingest run", http.StatusInternalServerError)
		return
	}

	workflowID := wfinternal.IngestSessionWorkflowIDKey + runID
	_, err := h.temporal.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{
		ID:        workflowID,
		TaskQueue: wfinternal.IngestTaskQueue,
	}, wfinternal.IngestSessionWorkflow, wfinternal.IngestSessionWorkflowInput{
		RunID:         runID,
		TermNumber:    int32(req.TermNumber),
		SessionNumber: int32(sessionNumber),
		Obdobi:        req.Obdobi,
		SkipVotes:     req.SkipVotes != nil && *req.SkipVotes,
	})
	if err != nil {
		_ = h.queries.MarkIngestRunFailed(r.Context(), dbsqlc.MarkIngestRunFailedParams{
			ID:    runID,
			Error: ptrOrNil("failed to start temporal workflow: " + err.Error()),
		})
		http.Error(w, "failed to start ingestion workflow", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusAccepted, gen.CreateIngestResponse{IngestRunId: runID, Status: "queued", WorkflowId: workflowID})
}

func (h *Handler) GetV1IngestRunsIngestRunId(w http.ResponseWriter, r *http.Request, ingestRunId string) {
	run, err := h.queries.GetIngestRunByID(r.Context(), ingestRunId)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	resp := gen.IngestRunResponse{
		IngestRunId:         run.ID,
		TargetTerm:          int(run.TargetTerm),
		TargetSessionNumber: int(run.TargetSessionNumber),
		Status:              run.Status,
		SourceRootUrl:       run.SourceRootUrl,
		ParserVersion:       run.ParserVersion,
		PagesTotal:          run.PagesTotal,
		PagesFailed:         run.PagesFailed,
	}

	counts, err := h.queries.GetIngestRunEntityCounts(r.Context(), run.ID)
	if err == nil {
		resp.MembersCount = &counts.MembersCount
		resp.AffiliationsCount = &counts.AffiliationsCount
		resp.SeatsCount = &counts.SeatsCount
	}

	// If DB says running/queued, check Temporal for external termination.
	if run.Status == "running" || run.Status == "queued" {
		workflowID := wfinternal.IngestSessionWorkflowIDKey + run.ID
		desc, err := h.temporal.DescribeWorkflowExecution(r.Context(), workflowID, "")
		if err == nil && desc.WorkflowExecutionInfo != nil {
			switch desc.WorkflowExecutionInfo.Status {
			case enumspb.WORKFLOW_EXECUTION_STATUS_TERMINATED:
				resp.Status = "terminated"
				if !h.cfg.ReadOnly {
					_ = h.queries.MarkIngestRunFailed(r.Context(), dbsqlc.MarkIngestRunFailedParams{
						ID:    run.ID,
						Error: ptrOrNil("workflow terminated externally"),
					})
				}
			case enumspb.WORKFLOW_EXECUTION_STATUS_CANCELED:
				resp.Status = "terminated"
				if !h.cfg.ReadOnly {
					_ = h.queries.MarkIngestRunFailed(r.Context(), dbsqlc.MarkIngestRunFailedParams{
						ID:    run.ID,
						Error: ptrOrNil("workflow cancelled"),
					})
				}
			case enumspb.WORKFLOW_EXECUTION_STATUS_TIMED_OUT:
				resp.Status = "failed"
				if !h.cfg.ReadOnly {
					_ = h.queries.MarkIngestRunFailed(r.Context(), dbsqlc.MarkIngestRunFailedParams{
						ID:    run.ID,
						Error: ptrOrNil("workflow timed out"),
					})
				}
			}
		}
	}
	if run.Error != nil {
		resp.Error = run.Error
	}
	if run.StartedAt.Valid {
		t := run.StartedAt.Time
		resp.StartedAt = &t
	}
	if run.FinishedAt.Valid {
		t := run.FinishedAt.Time
		resp.FinishedAt = &t
	}
	writeJSON(w, http.StatusOK, resp)
}

// --- Summarize ---

func (h *Handler) PostV1SummarizeSessionsSessionNumber(w http.ResponseWriter, r *http.Request, sessionNumber int) {
	if !h.requireWritable(w) {
		return
	}

	var req gen.CreateSummaryRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Mode != gen.CreateSummaryRunRequestModeFull && req.Mode != gen.CreateSummaryRunRequestModeTest {
		http.Error(w, "mode must be 'full' or 'test'", http.StatusBadRequest)
		return
	}
	if req.TermNumber <= 0 {
		http.Error(w, "term_number is required", http.StatusBadRequest)
		return
	}

	webEnrichmentEnabled := true
	if req.WebEnrichmentEnabled != nil {
		webEnrichmentEnabled = *req.WebEnrichmentEnabled
	}

	runID := time.Now().UTC().Format("20060102150405.000000000")

	if err := h.queries.CreateSummaryRun(r.Context(), dbsqlc.CreateSummaryRunParams{
		ID:                  runID,
		TargetTerm:          int32(req.TermNumber),
		TargetSessionNumber: int32(sessionNumber),
		Mode:                string(req.Mode),
	}); err != nil {
		http.Error(w, "failed to create summary run", http.StatusInternalServerError)
		return
	}

	workflowID := wfinternal.SummaryWorkflowIDKey + runID
	_, err := h.temporal.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{
		ID:        workflowID,
		TaskQueue: wfinternal.SummaryTaskQueue,
	}, wfinternal.SummaryWorkflow, wfinternal.SummaryWorkflowInput{
		RunID:                runID,
		TermNumber:           int(req.TermNumber),
		SessionNumber:        sessionNumber,
		Mode:                 string(req.Mode),
		WebEnrichmentEnabled: webEnrichmentEnabled,
	})
	if err != nil {
		_ = h.queries.MarkSummaryRunFailed(r.Context(), dbsqlc.MarkSummaryRunFailedParams{
			ID:    runID,
			Error: ptrOrNil("failed to start temporal workflow: " + err.Error()),
		})
		http.Error(w, "failed to start summarization workflow", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusAccepted, gen.CreateSummaryRunResponse{
		SummaryRunId: runID,
		Status:       "queued",
		WorkflowId:   workflowID,
	})
}

func (h *Handler) GetV1SummarizeRunsSummaryRunId(w http.ResponseWriter, r *http.Request, summaryRunId string) {
	run, err := h.queries.GetSummaryRunByID(r.Context(), summaryRunId)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	resp := gen.SummaryRunResponse{
		SummaryRunId:        run.ID,
		TargetTerm:          int(run.TargetTerm),
		TargetSessionNumber: int(run.TargetSessionNumber),
		Mode:                run.Mode,
		Status:              run.Status,
		CompletedChunks:     int(run.CompletedChunks),
	}

	if run.CurrentStage != nil {
		resp.CurrentStage = run.CurrentStage
	}
	if run.TotalChunks != nil {
		v := int(*run.TotalChunks)
		resp.TotalChunks = &v
	}
	if run.Error != nil {
		resp.Error = run.Error
	}
	if run.StartedAt.Valid {
		t := run.StartedAt.Time
		resp.StartedAt = &t
	}
	if run.FinishedAt.Valid {
		t := run.FinishedAt.Time
		resp.FinishedAt = &t
	}

	// If DB says running/queued, check Temporal for external termination.
	if run.Status == "running" || run.Status == "queued" {
		workflowID := wfinternal.SummaryWorkflowIDKey + run.ID
		desc, err := h.temporal.DescribeWorkflowExecution(r.Context(), workflowID, "")
		if err == nil && desc.WorkflowExecutionInfo != nil {
			switch desc.WorkflowExecutionInfo.Status {
			case enumspb.WORKFLOW_EXECUTION_STATUS_TERMINATED,
				enumspb.WORKFLOW_EXECUTION_STATUS_CANCELED:
				resp.Status = "failed"
				if !h.cfg.ReadOnly {
					_ = h.queries.MarkSummaryRunFailed(r.Context(), dbsqlc.MarkSummaryRunFailedParams{
						ID:    run.ID,
						Error: ptrOrNil("workflow terminated externally"),
					})
				}
			case enumspb.WORKFLOW_EXECUTION_STATUS_TIMED_OUT:
				resp.Status = "failed"
				if !h.cfg.ReadOnly {
					_ = h.queries.MarkSummaryRunFailed(r.Context(), dbsqlc.MarkSummaryRunFailedParams{
						ID:    run.ID,
						Error: ptrOrNil("workflow timed out"),
					})
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

// --- Enrich Summary ---

func (h *Handler) PostV1EnrichSummariesSummaryId(w http.ResponseWriter, r *http.Request, summaryId int64) {
	if !h.requireWritable(w) {
		return
	}

	var req gen.CreateEnrichSummaryRequest
	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
	}

	webEnrichmentEnabled := true
	if req.WebEnrichmentEnabled != nil {
		webEnrichmentEnabled = *req.WebEnrichmentEnabled
	}
	nkodEnrichmentEnabled := true
	if req.NkodEnrichmentEnabled != nil {
		nkodEnrichmentEnabled = *req.NkodEnrichmentEnabled
	}

	// Look up the existing summary
	row, err := h.queries.GetSummaryByID(r.Context(), summaryId)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	runID := time.Now().UTC().Format("20060102150405.000000000")

	if err := h.queries.CreateSummaryRun(r.Context(), dbsqlc.CreateSummaryRunParams{
		ID:                  runID,
		TargetTerm:          row.TermNumber,
		TargetSessionNumber: row.SessionNumber,
		Mode:                "enrich",
	}); err != nil {
		http.Error(w, "failed to create enrich run", http.StatusInternalServerError)
		return
	}

	workflowID := wfinternal.EnrichWorkflowIDKey + runID
	_, err = h.temporal.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{
		ID:        workflowID,
		TaskQueue: wfinternal.SummaryTaskQueue,
	}, wfinternal.EnrichSummaryWorkflow, wfinternal.EnrichWorkflowInput{
		SummaryID:             summaryId,
		RunID:                 runID,
		WebEnrichmentEnabled:  webEnrichmentEnabled,
		NkodEnrichmentEnabled: nkodEnrichmentEnabled,
	})
	if err != nil {
		_ = h.queries.MarkSummaryRunFailed(r.Context(), dbsqlc.MarkSummaryRunFailedParams{
			ID:    runID,
			Error: ptrOrNil("failed to start enrich workflow: " + err.Error()),
		})
		http.Error(w, "failed to start enrichment workflow", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusAccepted, gen.CreateSummaryRunResponse{
		SummaryRunId: runID,
		Status:       "queued",
		WorkflowId:   workflowID,
	})
}

// --- Helpers ---

const defaultTerm int32 = 10

func (h *Handler) requireWritable(w http.ResponseWriter) bool {
	if !h.cfg.ReadOnly {
		return true
	}

	writeJSON(w, http.StatusForbidden, map[string]string{"error": "api is running in read-only mode"})
	return false
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func ptrOrNil(v string) *string {
	if v == "" {
		return nil
	}
	x := v
	return &x
}

func pspStenprotSourceRootURL(termNumber int32) string {
	switch termNumber {
	case 9:
		return "https://www.psp.cz/eknih/2021ps/stenprot"
	case 10:
		return "https://www.psp.cz/eknih/2025ps/stenprot"
	default:
		return "https://www.psp.cz/eknih/2025ps/stenprot"
	}
}

func isHiddenTranscriptText(text string) bool {
	return strings.TrimSpace(text) == "Neautorizováno!"
}

func int32PtrToIntPtr(v *int32) *int {
	if v == nil {
		return nil
	}
	i := int(*v)
	return &i
}

func splitDisplayName(fullName string) (string, string) {
	parts := strings.Fields(cleanPersonName(fullName))
	if len(parts) == 0 {
		return "", ""
	}
	if len(parts) == 1 {
		return parts[0], parts[0]
	}
	return strings.Join(parts[:len(parts)-1], " "), parts[len(parts)-1]
}

func seatNumberString(seatNumber *int32) string {
	if seatNumber == nil {
		return ""
	}
	return fmt.Sprintf("%d", *seatNumber)
}

func pspPhotoURL(termNumber int32, pspPersonID int32) string {
	termPath := "2025ps"
	switch termNumber {
	case 9:
		termPath = "2021ps"
	case 10:
		termPath = "2025ps"
	}
	return fmt.Sprintf("https://www.psp.cz/eknih/cdrom/%s/eknih/%s/poslanci/i%d.jpg", termPath, termPath, pspPersonID)
}

func cleanPersonName(fullName string) string {
	parts := strings.Fields(strings.TrimSpace(fullName))
	for len(parts) > 0 && looksLikeTitleToken(parts[0]) {
		parts = parts[1:]
	}
	for len(parts) > 0 && looksLikeTitleToken(parts[len(parts)-1]) {
		parts = parts[:len(parts)-1]
	}
	for i, part := range parts {
		parts[i] = strings.Trim(part, ",")
	}
	return strings.Join(parts, " ")
}

func looksLikeTitleToken(token string) bool {
	normalized := strings.Trim(token, ",. ")
	if normalized == "" {
		return false
	}
	known := map[string]struct{}{
		"Bc": {}, "BcA": {}, "Mgr": {}, "MgA": {}, "Ing": {}, "Ingarch": {}, "JUDr": {},
		"MUDr": {}, "MDDr": {}, "MVDr": {}, "PhDr": {}, "RNDr": {}, "PaedDr": {}, "PharmDr": {},
		"doc": {}, "Doc": {}, "prof": {}, "Prof": {}, "CSc": {}, "DrSc": {}, "PhD": {}, "MBA": {},
		"MPA": {}, "DBA": {}, "LLM": {}, "DiS": {}, "et": {},
	}
	collapsed := strings.ReplaceAll(strings.ReplaceAll(normalized, " ", ""), "-", "")
	if _, ok := known[collapsed]; ok {
		return true
	}
	if strings.Contains(token, ".") {
		return true
	}
	return len([]rune(normalized)) <= 5 && normalized == strings.ToUpper(normalized)
}

func sortedKeys(values map[string]struct{}) []string {
	items := make([]string, 0, len(values))
	for item := range values {
		if strings.TrimSpace(item) == "" {
			continue
		}
		items = append(items, item)
	}
	sort.Strings(items)
	return items
}

func classifyOrganizationType(raw string) string {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(normalized, "committee") || strings.Contains(normalized, "výbor"):
		return "committee"
	case strings.Contains(normalized, "commission") || strings.Contains(normalized, "komis"):
		return "commission"
	case strings.Contains(normalized, "delegation") || strings.Contains(normalized, "deleg"):
		return "delegation"
	default:
		return normalized
	}
}

func normalizeRoleLabel(orgType, functionName, generalFunctionKey string) string {
	name := strings.ToLower(strings.TrimSpace(functionName))
	if name == "" {
		switch strings.TrimSpace(generalFunctionKey) {
		case "chair":
			name = "předseda"
		case "vice-chair":
			name = "místopředseda"
		}
	}
	if name == "" || classifyOrganizationType(orgType) == "committee" || classifyOrganizationType(orgType) == "commission" || classifyOrganizationType(orgType) == "delegation" {
		return ""
	}
	return name
}

func nonEmptyString(value *string, fallback string) string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return fallback
	}
	return strings.TrimSpace(*value)
}

func partyAbbreviation(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	mapping := map[string]string{
		"ANO 2011":       "ANO 2011",
		"ANO2011":        "ANO 2011",
		"Motoristé sobě": "MS",
		"TOP 09":         "TOP 09",
		"TOP09":          "TOP 09",
		"KDU-ČSL":        "KDU-ČSL",
		"Piráti":         "Piráti",
		"STAN":           "STAN",
		"ODS":            "ODS",
		"SPD":            "SPD",
	}
	if mapped, ok := mapping[trimmed]; ok {
		return mapped
	}
	return trimmed
}

func canonicalPartyName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "Nezařazení"
	}
	mapping := map[string]string{
		"ANO":                        "ANO 2011",
		"ANO 2011":                   "ANO 2011",
		"ANO2011":                    "ANO 2011",
		"STAN":                       "STAN",
		"Starostové a nezávislí":     "STAN",
		"Piráti":                     "Piráti",
		"Česká pirátská strana":      "Piráti",
		"MS":                         "Motoristé sobě",
		"Motoristé sobě":             "Motoristé sobě",
		"TOP09":                      "TOP 09",
		"TOP 09":                     "TOP 09",
		"SPD":                        "SPD",
		"Svoboda a přímá demokracie": "SPD",
	}
	if mapped, ok := mapping[trimmed]; ok {
		return mapped
	}
	return trimmed
}

func parseSeatNumber(value string) int {
	if strings.TrimSpace(value) == "" {
		return 1 << 30
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 1 << 30
	}
	return parsed
}

func formatOpenDataDate(t time.Time) string {
	return t.Format("02-01-2006")
}

func deriveSessionTime(sourceURL string, isStart bool) string {
	_ = sourceURL
	if isStart {
		return ""
	}
	return ""
}

func pspStenprotSessionURL(termNumber, sessionNumber int32) string {
	termPath := "2025ps"
	if termNumber == 9 {
		termPath = "2021ps"
	}
	return fmt.Sprintf("https://www.psp.cz/eknih/%s/stenprot/%03dschuz/", termPath, sessionNumber)
}

func pspAudioURL(termNumber int32, days []dbsqlc.GetSessionDaysRow) string {
	termPath := "2025ps"
	if termNumber == 9 {
		termPath = "2021ps"
	}
	if len(days) > 0 && days[0].DayDate.Valid {
		day := days[0].DayDate.Time
		return fmt.Sprintf("https://www.psp.cz/eknih/%s/audio/%04d/%02d/%02d/", termPath, day.Year(), day.Month(), day.Day())
	}
	return fmt.Sprintf("https://www.psp.cz/eknih/%s/audio/index.htm", termPath)
}

func cleanOpenDataTranscript(text string) string {
	cleaned := strings.ReplaceAll(text, "***\nNeautorizováno!", "")
	cleaned = strings.ReplaceAll(cleaned, "***\n\nNeautorizováno!", "")
	cleaned = strings.ReplaceAll(cleaned, "***\nNeautorizováno!\n", "")
	cleaned = strings.ReplaceAll(cleaned, "Neautorizováno!", "")
	return strings.TrimSpace(cleaned)
}

func nonEmptyOrPtr(primary, fallback *string) string {
	if primary != nil && strings.TrimSpace(*primary) != "" {
		return strings.TrimSpace(*primary)
	}
	if fallback != nil && strings.TrimSpace(*fallback) != "" {
		return strings.TrimSpace(*fallback)
	}
	return ""
}

func nonEmptyStringValue(primary, fallback string) string {
	if strings.TrimSpace(primary) != "" {
		return strings.TrimSpace(primary)
	}
	return strings.TrimSpace(fallback)
}

func int32PtrValue(v *int32) int {
	if v == nil {
		return 0
	}
	return int(*v)
}

func normalizeVoteResult(label string, passed bool) string {
	normalized := strings.ToLower(strings.TrimSpace(label))
	switch {
	case strings.Contains(normalized, "přijat"), strings.Contains(normalized, "schválen"), passed:
		return "schváleno"
	case strings.Contains(normalized, "zamítn"), strings.Contains(normalized, "nepřijat"):
		return "zamítnuto"
	default:
		return label
	}
}

func defaultPagination(limitP, offsetP *int, defaultLimit int) (int, int) {
	limit := defaultLimit
	offset := 0
	if limitP != nil && *limitP > 0 {
		limit = *limitP
	}
	if offsetP != nil && *offsetP >= 0 {
		offset = *offsetP
	}
	return limit, offset
}
