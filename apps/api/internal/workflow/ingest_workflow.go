package workflow

import (
	"context"
	"fmt"
	"strings"
	"time"

	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
	"github.com/jakubdolezal/nku-26/internal/hlidac"
	"github.com/jakubdolezal/nku-26/internal/ingest"
	"github.com/jakubdolezal/nku-26/internal/jobs"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	IngestTaskQueue            = "ingest-session-task-queue"
	IngestSessionWorkflowIDKey = "ingest-run-"
	ScrapeSessionActivityName  = "scrape-session-dataset"
	ScrapeMembersActivityName  = "scrape-members-dataset"

	DiscoverSessionActivityName    = "discover-session"
	FetchSpeechBatchActivityName   = "fetch-speech-batch"
	ScrapeSessionVotesActivityName = "scrape-session-votes-dataset"
	FinalizeIngestActivityName     = "finalize-ingest"
)

// --- Workflow input ---

type IngestSessionWorkflowInput struct {
	RunID         string `json:"run_id"`
	TermNumber    int32  `json:"term_number"`
	SessionNumber int32  `json:"session_number"`
	Obdobi        int    `json:"obdobi"`
	SkipVotes     bool   `json:"skip_votes"`
}

// --- Activity inputs / outputs ---

type DiscoverSessionInput struct {
	RunID         string `json:"run_id"`
	TermNumber    int32  `json:"term_number"`
	SessionNumber int32  `json:"session_number"`
	Obdobi        int    `json:"obdobi"`
}

type DiscoverSessionOutput struct {
	TotalRecords int `json:"total_records"`
	TotalPages   int `json:"total_pages"`
	PageSize     int `json:"page_size"`
}

type FetchSpeechBatchInput struct {
	RunID         string `json:"run_id"`
	TermNumber    int32  `json:"term_number"`
	SessionNumber int32  `json:"session_number"`
	Obdobi        int    `json:"obdobi"`
	Page          int    `json:"page"`
}

type FetchSpeechBatchOutput struct {
	RecordsFetched int `json:"records_fetched"`
}

type FinalizeIngestInput struct {
	RunID         string `json:"run_id"`
	TermNumber    int32  `json:"term_number"`
	SessionNumber int32  `json:"session_number"`
}

type ScrapeSessionVotesInput struct {
	RunID         string `json:"run_id"`
	TermNumber    int32  `json:"term_number"`
	SessionNumber int32  `json:"session_number"`
}

type ScrapeSessionVotesOutput struct {
	Pages int `json:"pages"`
	Votes int `json:"votes"`
}

type ScrapeSessionInput struct {
	RunID         string `json:"run_id"`
	TermNumber    int32  `json:"term_number"`
	SessionNumber int32  `json:"session_number"`
}

type ScrapeSessionOutput struct {
	Pages      int `json:"pages"`
	Members    int `json:"members"`
	Utterances int `json:"utterances"`
	Votes      int `json:"votes"`
}

type MemberScrapeWorkflowInput struct {
	RunID      string `json:"run_id"`
	TermNumber int32  `json:"term_number"`
}

type ScrapeMembersInput struct {
	RunID      string `json:"run_id"`
	TermNumber int32  `json:"term_number"`
}

type ScrapeMembersOutput struct {
	Pages        int `json:"pages"`
	Members      int `json:"members"`
	Affiliations int `json:"affiliations"`
	Seats        int `json:"seats"`
}

// --- Workflow ---

func IngestSessionWorkflow(ctx workflow.Context, input IngestSessionWorkflowInput) error {
	logger := workflow.GetLogger(ctx)

	// Stage 1: Discover session via Hlidac API (fetches page 1 + total count)
	discoverOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}
	var discoverOut DiscoverSessionOutput
	if err := workflow.ExecuteActivity(
		workflow.WithActivityOptions(ctx, discoverOpts),
		DiscoverSessionActivityName,
		DiscoverSessionInput{
			RunID:         input.RunID,
			TermNumber:    input.TermNumber,
			SessionNumber: input.SessionNumber,
			Obdobi:        input.Obdobi,
		},
	).Get(ctx, &discoverOut); err != nil {
		return fmt.Errorf("discover session: %w", err)
	}
	logger.Info("session discovered",
		"total_records", discoverOut.TotalRecords,
		"total_pages", discoverOut.TotalPages,
	)

	voteScrapeOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 15 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}

	if discoverOut.TotalPages <= 1 {
		if !input.SkipVotes {
			var voteScrapeOut ScrapeSessionVotesOutput
			if err := workflow.ExecuteActivity(
				workflow.WithActivityOptions(ctx, voteScrapeOpts),
				ScrapeSessionVotesActivityName,
				ScrapeSessionVotesInput{
					RunID:         input.RunID,
					TermNumber:    input.TermNumber,
					SessionNumber: input.SessionNumber,
				},
			).Get(ctx, &voteScrapeOut); err != nil {
				return fmt.Errorf("scrape session votes: %w", err)
			}
		}

		// Page 1 was already fetched in DiscoverSession; finalize.
		if err := workflow.ExecuteActivity(
			workflow.WithActivityOptions(ctx, discoverOpts),
			FinalizeIngestActivityName,
			FinalizeIngestInput{
				RunID:         input.RunID,
				TermNumber:    input.TermNumber,
				SessionNumber: input.SessionNumber,
			},
		).Get(ctx, nil); err != nil {
			return fmt.Errorf("finalize ingest: %w", err)
		}
		logger.Info("ingest completed (single page)", "run_id", input.RunID)
		return nil
	}

	// Stage 2: Fan-out remaining pages (page 1 already done in Discover)
	fetchOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}
	fetchCtx := workflow.WithActivityOptions(ctx, fetchOpts)

	futures := make([]workflow.Future, 0, discoverOut.TotalPages-1)
	for page := 2; page <= discoverOut.TotalPages; page++ {
		f := workflow.ExecuteActivity(fetchCtx, FetchSpeechBatchActivityName, FetchSpeechBatchInput{
			RunID:         input.RunID,
			TermNumber:    input.TermNumber,
			SessionNumber: input.SessionNumber,
			Obdobi:        input.Obdobi,
			Page:          page,
		})
		futures = append(futures, f)
	}

	totalFetched := discoverOut.TotalRecords // page 1 count approximation
	for i, f := range futures {
		var out FetchSpeechBatchOutput
		if err := f.Get(ctx, &out); err != nil {
			return fmt.Errorf("fetch speech batch page %d: %w", i+2, err)
		}
		totalFetched += out.RecordsFetched
	}

	// Stage 3: Scrape votes
	if !input.SkipVotes {
		var voteScrapeOut ScrapeSessionVotesOutput
		if err := workflow.ExecuteActivity(
			workflow.WithActivityOptions(ctx, voteScrapeOpts),
			ScrapeSessionVotesActivityName,
			ScrapeSessionVotesInput{
				RunID:         input.RunID,
				TermNumber:    input.TermNumber,
				SessionNumber: input.SessionNumber,
			},
		).Get(ctx, &voteScrapeOut); err != nil {
			return fmt.Errorf("scrape session votes: %w", err)
		}
		logger.Info("session votes scraped", "pages", voteScrapeOut.Pages, "votes", voteScrapeOut.Votes)
	}

	// Stage 4: Finalize
	if err := workflow.ExecuteActivity(
		workflow.WithActivityOptions(ctx, discoverOpts),
		FinalizeIngestActivityName,
		FinalizeIngestInput{
			RunID:         input.RunID,
			TermNumber:    input.TermNumber,
			SessionNumber: input.SessionNumber,
		},
	).Get(ctx, nil); err != nil {
		return fmt.Errorf("finalize ingest: %w", err)
	}

	logger.Info("ingest completed",
		"run_id", input.RunID,
		"total_fetched", totalFetched,
	)
	return nil
}

func MemberScrapeWorkflow(ctx workflow.Context, input MemberScrapeWorkflowInput) error {
	logger := workflow.GetLogger(ctx)

	scrapeOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 15 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}
	var scrapeOut ScrapeMembersOutput
	if err := workflow.ExecuteActivity(
		workflow.WithActivityOptions(ctx, scrapeOpts),
		ScrapeMembersActivityName,
		ScrapeMembersInput{
			RunID:      input.RunID,
			TermNumber: input.TermNumber,
		},
	).Get(ctx, &scrapeOut); err != nil {
		return fmt.Errorf("scrape members: %w", err)
	}

	logger.Info("member scrape completed",
		"run_id", input.RunID,
		"pages", scrapeOut.Pages,
		"members", scrapeOut.Members,
		"affiliations", scrapeOut.Affiliations,
		"seats", scrapeOut.Seats,
	)
	return nil
}

// --- Activity implementations ---

type IngestActivities struct {
	Queries  *dbsqlc.Queries
	Ingestor *ingest.Service
	Hlidac   *hlidac.Client
	Runner   jobs.Runner
}

func (a *IngestActivities) ScrapeSessionDataset(ctx context.Context, input ScrapeSessionInput) (*ScrapeSessionOutput, error) {
	run, err := a.Queries.GetIngestRunByID(ctx, input.RunID)
	if err != nil {
		return nil, fmt.Errorf("load ingest run: %w", err)
	}

	sourceRootURL := run.SourceRootUrl
	if sourceRootURL == "" || strings.HasPrefix(sourceRootURL, "hlidac://") {
		sourceRootURL = defaultPSPSourceRootURL(input.TermNumber)
	}

	_ = a.Queries.MarkIngestRunRunning(ctx, input.RunID)
	res, err := a.Runner.RunWithInput(ctx, input.RunID, map[string]any{
		"job_type":        "session_ingest",
		"term_number":     input.TermNumber,
		"session_number":  input.SessionNumber,
		"source_root_url": sourceRootURL,
	}, nil)
	if err != nil {
		_ = markRunFailed(a.Queries, input.RunID, err.Error())
		return nil, fmt.Errorf("run session_ingest job: %w", err)
	}
	if res.Status != "completed" {
		msg := res.Error
		if msg == "" {
			msg = "session_ingest job did not complete"
		}
		_ = markRunFailed(a.Queries, input.RunID, msg)
		return nil, fmt.Errorf("%s", msg)
	}

	dataset, err := ingest.LoadDataset(res.OutDir)
	if err != nil {
		_ = markRunFailed(a.Queries, input.RunID, err.Error())
		return nil, fmt.Errorf("load dataset artifact: %w", err)
	}
	if _, err := a.Ingestor.PersistRun(ctx, input.RunID, dataset); err != nil {
		_ = markRunFailed(a.Queries, input.RunID, err.Error())
		return nil, fmt.Errorf("persist scraped dataset: %w", err)
	}
	if err := a.Queries.MarkIngestRunCompleted(ctx, input.RunID); err != nil {
		return nil, fmt.Errorf("mark ingest run completed: %w", err)
	}

	return &ScrapeSessionOutput{
		Pages:      len(dataset.Pages),
		Members:    len(dataset.Members),
		Utterances: len(dataset.Utterances),
		Votes:      len(dataset.Votes),
	}, nil
}

func (a *IngestActivities) ScrapeMembersDataset(ctx context.Context, input ScrapeMembersInput) (*ScrapeMembersOutput, error) {
	run, err := a.Queries.GetIngestRunByID(ctx, input.RunID)
	if err != nil {
		return nil, fmt.Errorf("load ingest run: %w", err)
	}

	sourceRootURL := run.SourceRootUrl
	if sourceRootURL == "" {
		sourceRootURL = defaultPSPSourceRootURL(input.TermNumber)
	}

	_ = a.Queries.MarkIngestRunRunning(ctx, input.RunID)
	res, err := a.Runner.RunWithInput(ctx, input.RunID, map[string]any{
		"job_type":        "member_roster_scrape",
		"term_number":     input.TermNumber,
		"source_root_url": sourceRootURL,
	}, nil)
	if err != nil {
		_ = markRunFailed(a.Queries, input.RunID, err.Error())
		return nil, fmt.Errorf("run member_roster_scrape job: %w", err)
	}
	if res.Status != "completed" {
		msg := res.Error
		if msg == "" {
			msg = "member_roster_scrape job did not complete"
		}
		_ = markRunFailed(a.Queries, input.RunID, msg)
		return nil, fmt.Errorf("%s", msg)
	}

	dataset, err := ingest.LoadDataset(res.OutDir)
	if err != nil {
		_ = markRunFailed(a.Queries, input.RunID, err.Error())
		return nil, fmt.Errorf("load dataset artifact: %w", err)
	}
	if err := a.Ingestor.PersistMembersAndAffiliations(
		ctx,
		input.RunID,
		dataset.Term.TermNumber,
		dataset.Members,
		dataset.MemberAffiliations,
		dataset.MemberSeats,
		dataset.OrganizationTypes,
		dataset.Organizations,
		dataset.OrganizationFunctions,
		dataset.MemberOrganizationMemberships,
		dataset.MemberOrganizationFunctions,
	); err != nil {
		_ = markRunFailed(a.Queries, input.RunID, err.Error())
		return nil, fmt.Errorf("persist member scrape dataset: %w", err)
	}
	if err := a.Ingestor.PersistPages(ctx, input.RunID, dataset.Pages); err != nil {
		_ = markRunFailed(a.Queries, input.RunID, err.Error())
		return nil, fmt.Errorf("persist member scrape pages: %w", err)
	}
	if err := a.Queries.MarkIngestRunCompleted(ctx, input.RunID); err != nil {
		return nil, fmt.Errorf("mark ingest run completed: %w", err)
	}

	return &ScrapeMembersOutput{
		Pages:        len(dataset.Pages),
		Members:      len(dataset.Members),
		Affiliations: len(dataset.MemberAffiliations),
		Seats:        len(dataset.MemberSeats),
	}, nil
}

func (a *IngestActivities) ScrapeSessionVotesDataset(ctx context.Context, input ScrapeSessionVotesInput) (*ScrapeSessionVotesOutput, error) {
	run, err := a.Queries.GetIngestRunByID(ctx, input.RunID)
	if err != nil {
		return nil, fmt.Errorf("load ingest run: %w", err)
	}

	sourceRootURL := run.SourceRootUrl
	if sourceRootURL == "" || strings.HasPrefix(sourceRootURL, "hlidac://") {
		sourceRootURL = defaultPSPSourceRootURL(input.TermNumber)
	}

	res, err := a.Runner.RunWithInput(ctx, input.RunID+"-votes", map[string]any{
		"job_type":        "session_votes_scrape",
		"term_number":     input.TermNumber,
		"session_number":  input.SessionNumber,
		"source_root_url": sourceRootURL,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("run session_votes_scrape job: %w", err)
	}
	if res.Status != "completed" {
		msg := res.Error
		if msg == "" {
			msg = "session_votes_scrape job did not complete"
		}
		return nil, fmt.Errorf("%s", msg)
	}

	dataset, err := ingest.LoadDataset(res.OutDir)
	if err != nil {
		return nil, fmt.Errorf("load vote dataset artifact: %w", err)
	}
	if err := a.Ingestor.PersistVoteDataset(ctx, input.RunID, dataset); err != nil {
		return nil, fmt.Errorf("persist vote dataset: %w", err)
	}

	return &ScrapeSessionVotesOutput{Pages: len(dataset.Pages), Votes: len(dataset.Votes)}, nil
}

func (a *IngestActivities) DiscoverSession(ctx context.Context, input DiscoverSessionInput) (*DiscoverSessionOutput, error) {
	// Fetch first page to get total count and persist first batch.
	resp, err := a.Hlidac.FetchSessionSpeechesPage(ctx, input.Obdobi, int(input.SessionNumber), 1)
	if err != nil {
		_ = a.Ingestor.PersistPages(ctx, input.RunID, []ingest.DatasetPage{hlidacPageMeta(input.Obdobi, input.SessionNumber, 1, "failed", err.Error(), nil)})
		return nil, fmt.Errorf("hlidac search page 1: %w", err)
	}
	_ = a.Ingestor.PersistPages(ctx, input.RunID, []ingest.DatasetPage{hlidacPageMeta(input.Obdobi, input.SessionNumber, 1, "ok", "", int32PtrFromInt(resp.Total))})

	// Mark run as running.
	_ = a.Queries.MarkIngestRunRunning(ctx, input.RunID)

	// Persist term + session meta.
	term := ingest.DatasetTerm{
		TermNumber: input.TermNumber,
		Label:      fmt.Sprintf("Období %d", input.Obdobi),
	}
	sourceURL := fmt.Sprintf("https://api.hlidacstatu.cz/api/v2/datasety/stenozaznamy-psp/hledat?dotaz=schuze:%d+AND+obdobi:%d", input.SessionNumber, input.Obdobi)
	session := ingest.DatasetSession{
		SessionNumber: input.SessionNumber,
		Status:        "known",
		SourceURL:     sourceURL,
	}
	if err := a.Ingestor.PersistSessionMeta(ctx, input.RunID, term, session, nil); err != nil {
		return nil, fmt.Errorf("persist session meta: %w", err)
	}

	// Persist first page of speeches.
	if len(resp.Results) > 0 {
		speeches := stenoToSpeechRecords(resp.Results)
		termID, sessionID, err := a.getTermAndSessionIDs(ctx, input.TermNumber, input.SessionNumber)
		if err != nil {
			return nil, err
		}
		if err := a.Ingestor.PersistSpeechBatch(ctx, input.RunID, termID, sessionID, speeches); err != nil {
			return nil, fmt.Errorf("persist first batch: %w", err)
		}
	}

	pageSize := len(resp.Results)
	if pageSize == 0 {
		pageSize = 1
	}
	totalPages := (resp.Total + pageSize - 1) / pageSize

	return &DiscoverSessionOutput{
		TotalRecords: resp.Total,
		TotalPages:   totalPages,
		PageSize:     pageSize,
	}, nil
}

func (a *IngestActivities) FetchSpeechBatch(ctx context.Context, input FetchSpeechBatchInput) (*FetchSpeechBatchOutput, error) {
	resp, err := a.Hlidac.FetchSessionSpeechesPage(ctx, input.Obdobi, int(input.SessionNumber), input.Page)
	if err != nil {
		_ = a.Ingestor.PersistPages(ctx, input.RunID, []ingest.DatasetPage{hlidacPageMeta(input.Obdobi, input.SessionNumber, input.Page, "failed", err.Error(), nil)})
		return nil, fmt.Errorf("hlidac search page %d: %w", input.Page, err)
	}
	_ = a.Ingestor.PersistPages(ctx, input.RunID, []ingest.DatasetPage{hlidacPageMeta(input.Obdobi, input.SessionNumber, input.Page, "ok", "", respCount(resp.Results))})

	if len(resp.Results) == 0 {
		return &FetchSpeechBatchOutput{RecordsFetched: 0}, nil
	}

	speeches := stenoToSpeechRecords(resp.Results)
	termID, sessionID, err := a.getTermAndSessionIDs(ctx, input.TermNumber, input.SessionNumber)
	if err != nil {
		return nil, err
	}
	if err := a.Ingestor.PersistSpeechBatch(ctx, input.RunID, termID, sessionID, speeches); err != nil {
		return nil, fmt.Errorf("persist batch page %d: %w", input.Page, err)
	}

	return &FetchSpeechBatchOutput{RecordsFetched: len(resp.Results)}, nil
}

func (a *IngestActivities) FinalizeIngest(ctx context.Context, input FinalizeIngestInput) error {
	sourceURL := fmt.Sprintf("https://api.hlidacstatu.cz/stenozaznamy-psp/obdobi/%d/schuze/%d", input.TermNumber, input.SessionNumber)
	if err := a.Ingestor.FinalizeIngest(ctx, input.RunID, input.TermNumber, input.SessionNumber, sourceURL); err != nil {
		_ = markRunFailed(a.Queries, input.RunID, err.Error())
		return err
	}
	return nil
}

func (a *IngestActivities) getTermAndSessionIDs(ctx context.Context, termNumber, sessionNumber int32) (int64, int64, error) {
	row, err := a.Queries.GetSessionByTermAndNumber(ctx, dbsqlc.GetSessionByTermAndNumberParams{
		TermNumber:    termNumber,
		SessionNumber: sessionNumber,
	})
	if err != nil {
		return 0, 0, fmt.Errorf("get session: %w", err)
	}
	return row.TermID, row.ID, nil
}

func markRunFailed(q *dbsqlc.Queries, runID string, msg string) error {
	return q.MarkIngestRunFailed(context.Background(), dbsqlc.MarkIngestRunFailedParams{
		ID:    runID,
		Error: &msg,
	})
}

func stenoToSpeechRecords(records []hlidac.StenoRecord) []ingest.SpeechRecord {
	out := make([]ingest.SpeechRecord, len(records))
	for i, r := range records {
		out[i] = ingest.SpeechRecord{
			HlidacId:        r.Id,
			Poradi:          r.Poradi,
			Date:            r.Datum,
			CeleJmeno:       r.CeleJmeno,
			OsobaId:         r.OsobaId,
			Funkce:          r.Funkce,
			Tema:            r.Tema,
			Text:            r.Text,
			PocetSlov:       r.PocetSlov,
			DobaProslovuSec: r.DobaProslovuSec,
			PolitickaStrana: r.PolitickaStrana,
			URL:             r.URL,
		}
	}
	return out
}

func hlidacPageMeta(obdobi int, sessionNumber int32, page int, parseStatus string, parseError string, contentBytes *int32) ingest.DatasetPage {
	return ingest.DatasetPage{
		URL:          fmt.Sprintf("https://api.hlidacstatu.cz/api/v2/datasety/stenozaznamy-psp/hledat?dotaz=schuze:%d+AND+obdobi:%d&strana=%d", sessionNumber, obdobi, page),
		HTTPStatus:   hlidacStatusCode(parseStatus),
		ContentHash:  nil,
		Encoding:     nil,
		ContentBytes: contentBytes,
		ParseStatus:  parseStatus,
		ParseError:   stringPtrOrNil(parseError),
	}
}

func defaultPSPSourceRootURL(termNumber int32) string {
	switch termNumber {
	case 9:
		return "https://www.psp.cz/eknih/2021ps/stenprot"
	case 10:
		return "https://www.psp.cz/eknih/2025ps/stenprot"
	default:
		return "https://www.psp.cz/eknih/2025ps/stenprot"
	}
}

func hlidacStatusCode(parseStatus string) int32 {
	if parseStatus == "ok" {
		return httpStatusOK
	}
	return 0
}

func stringPtrOrNil(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func respCount[T any](items []T) *int32 {
	count := int32(len(items))
	return &count
}

func int32PtrFromInt(value int) *int32 {
	converted := int32(value)
	return &converted
}

const httpStatusOK int32 = 200
