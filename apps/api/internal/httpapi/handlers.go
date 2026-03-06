package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jakubdolezal/nku-26/gen"
	"github.com/jakubdolezal/nku-26/internal/config"
	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
	"github.com/jakubdolezal/nku-26/internal/jobs"
	"github.com/jakubdolezal/nku-26/internal/scraper"
	wfinternal "github.com/jakubdolezal/nku-26/internal/workflow"
	openapi_types "github.com/oapi-codegen/runtime/types"
	enumspb "go.temporal.io/api/enums/v1"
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
	runner   jobs.Runner
}

func New(cfg config.Config, db Pinger, queries *dbsqlc.Queries, temporal client.Client) *Handler {
	return &Handler{
		cfg:      cfg,
		db:       db,
		queries:  queries,
		temporal: temporal,
		runner: jobs.Runner{
			Image:    cfg.PythonJobsImage,
			WorkRoot: cfg.PythonJobsWorkRoot,
		},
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
	writeJSON(w, http.StatusOK, gen.SummaryResponse{
		SessionNumber:   sessionNumber,
		Type:            gen.SummaryResponseType(summary.SummaryType),
		Language:        gen.Cs,
		Version:         int(summary.Version),
		ContentMarkdown: summary.ContentMarkdown,
		ContentJson:     &contentJSON,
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

var sessionDirRe = regexp.MustCompile(`(\d{3})schuz`)

func (h *Handler) PostV1IngestAll(w http.ResponseWriter, r *http.Request) {
	var req gen.CreateIngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Mode != gen.Full {
		http.Error(w, "only mode=full is supported", http.StatusBadRequest)
		return
	}
	if req.TermNumber <= 0 {
		http.Error(w, "term_number is required", http.StatusBadRequest)
		return
	}

	sourceRootURL := req.SourceRootUrl
	if sourceRootURL == nil || *sourceRootURL == "" {
		sourceRootURL = ptrOrNil("https://www.psp.cz/eknih/2025ps/stenprot")
	}

	// Scrape the stenprot index to discover all session numbers.
	sc := scraper.New()
	indexURL := scraper.FindBaseURL(*sourceRootURL) + "/index.htm"
	doc, err := sc.FetchDocument(indexURL)
	if err != nil {
		http.Error(w, "failed to fetch stenprot index: "+err.Error(), http.StatusBadGateway)
		return
	}

	sessionNums := map[int]struct{}{}
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		if m := sessionDirRe.FindStringSubmatch(href); m != nil {
			n, _ := strconv.Atoi(m[1])
			if n > 0 {
				sessionNums[n] = struct{}{}
			}
		}
	})

	if len(sessionNums) == 0 {
		http.Error(w, "no sessions found on index page", http.StatusNotFound)
		return
	}

	// Sort session numbers.
	sorted := make([]int, 0, len(sessionNums))
	for n := range sessionNums {
		sorted = append(sorted, n)
	}
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[i] > sorted[j] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}

	var runs []gen.BatchIngestRunItem
	for _, sessionNum := range sorted {
		runID := fmt.Sprintf("%s.s%03d", time.Now().UTC().Format("20060102150405.000000000"), sessionNum)

		if err := h.queries.CreateIngestRun(r.Context(), dbsqlc.CreateIngestRunParams{
			ID:                  runID,
			TargetTerm:          int32(req.TermNumber),
			TargetSessionNumber: int32(sessionNum),
			SourceRootUrl:       *sourceRootURL,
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
			SourceRootURL: *sourceRootURL,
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
	var req gen.CreateIngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Mode != gen.Full {
		http.Error(w, "only mode=full is supported", http.StatusBadRequest)
		return
	}
	if req.TermNumber <= 0 {
		http.Error(w, "term_number is required", http.StatusBadRequest)
		return
	}

	runID := time.Now().UTC().Format("20060102150405.000000000")
	sourceRootURL := req.SourceRootUrl
	if sourceRootURL == nil || *sourceRootURL == "" {
		sourceRootURL = ptrOrNil("https://www.psp.cz/eknih/2025ps/stenprot")
	}

	if err := h.queries.CreateIngestRun(r.Context(), dbsqlc.CreateIngestRunParams{
		ID:                  runID,
		TargetTerm:          int32(req.TermNumber),
		TargetSessionNumber: int32(sessionNumber),
		SourceRootUrl:       *sourceRootURL,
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
		SourceRootURL: *sourceRootURL,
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

	// If DB says running/queued, check Temporal for external termination.
	if run.Status == "running" || run.Status == "queued" {
		workflowID := wfinternal.IngestSessionWorkflowIDKey + run.ID
		desc, err := h.temporal.DescribeWorkflowExecution(r.Context(), workflowID, "")
		if err == nil && desc.WorkflowExecutionInfo != nil {
			switch desc.WorkflowExecutionInfo.Status {
			case enumspb.WORKFLOW_EXECUTION_STATUS_TERMINATED:
				resp.Status = "terminated"
				_ = h.queries.MarkIngestRunFailed(r.Context(), dbsqlc.MarkIngestRunFailedParams{
					ID:    run.ID,
					Error: ptrOrNil("workflow terminated externally"),
				})
			case enumspb.WORKFLOW_EXECUTION_STATUS_CANCELED:
				resp.Status = "terminated"
				_ = h.queries.MarkIngestRunFailed(r.Context(), dbsqlc.MarkIngestRunFailedParams{
					ID:    run.ID,
					Error: ptrOrNil("workflow cancelled"),
				})
			case enumspb.WORKFLOW_EXECUTION_STATUS_TIMED_OUT:
				resp.Status = "failed"
				_ = h.queries.MarkIngestRunFailed(r.Context(), dbsqlc.MarkIngestRunFailedParams{
					ID:    run.ID,
					Error: ptrOrNil("workflow timed out"),
				})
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

// --- Helpers ---

const defaultTerm int32 = 10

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

func int32PtrToIntPtr(v *int32) *int {
	if v == nil {
		return nil
	}
	i := int(*v)
	return &i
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
