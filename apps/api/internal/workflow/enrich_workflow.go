package workflow

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
	"github.com/jakubdolezal/nku-26/internal/summary"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	EnrichWorkflowIDKey = "enrich-summary-"

	FetchSummaryForEnrichActivityName = "fetch-summary-for-enrich-activity"
	RunWebEnricherActivityName        = "run-web-enricher-activity"
	RunNkodEnricherActivityName       = "run-nkod-enricher-activity"
	PersistEnrichResultsActivityName  = "persist-enrich-results-activity"
)

type EnrichWorkflowInput struct {
	SummaryID             int64  `json:"summary_id"`
	RunID                 string `json:"run_id"`
	WebEnrichmentEnabled  bool   `json:"web_enrichment_enabled"`
	NkodEnrichmentEnabled bool   `json:"nkod_enrichment_enabled"`
}

// FetchSummaryResult is returned by FetchSummaryForEnrich.
type FetchSummaryResult struct {
	WorkspacePath   string `json:"workspace_path"`
	SummaryMarkdown string `json:"summary_markdown"`
	SessionID       int64  `json:"session_id"`
	SessionNumber   int32  `json:"session_number"`
	TermNumber      int32  `json:"term_number"`
}

// RunWebEnricherInput is the input for the web enrichment Docker job.
type RunWebEnricherInput struct {
	SummaryMarkdown string `json:"summary_markdown"`
	RunID           string `json:"run_id"`
}

// RunWebEnricherOutput is the output of the web enricher.
type RunWebEnricherOutput struct {
	SummaryFile    string `json:"summary_file"`
	WebSourcesFile string `json:"web_sources_file"`
	// EnrichedMarkdown is passed in-memory to the next stage.
	EnrichedMarkdown string `json:"enriched_markdown"`
}

// RunNkodEnricherInput is the input for the NKOD enrichment Docker job.
type RunNkodEnricherInput struct {
	SummaryMarkdown string `json:"summary_markdown"`
	RunID           string `json:"run_id"`
	WorkspacePath   string `json:"workspace_path"`
}

// RunNkodEnricherOutput is the output of the NKOD enricher.
type RunNkodEnricherOutput struct {
	SummaryFile     string `json:"summary_file"`
	NkodSourcesFile string `json:"nkod_sources_file"`
}

// PersistEnrichInput is the input for persisting enrichment results.
type PersistEnrichInput struct {
	SummaryFile    string `json:"summary_file"`
	WebSourcesFile string `json:"web_sources_file"`
	SessionID      int64  `json:"session_id"`
	RunID          string `json:"run_id"`
}

// EnrichSummaryWorkflow runs enrichment on an existing summary.
// Steps are conditional based on input flags:
// 1. FetchSummaryForEnrich — read summary from DB
// 2a. RunWebEnricher — run web enrichment (if enabled)
// 2b. RunNkodEnricher — run NKOD enrichment (if enabled)
// 3. PersistEnrichResults — store enriched summary as new version
func EnrichSummaryWorkflow(ctx workflow.Context, input EnrichWorkflowInput) error {
	// Stage 1: Fetch summary from DB
	fetchAO := workflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}
	fetchCtx := workflow.WithActivityOptions(ctx, fetchAO)

	var fetchResult FetchSummaryResult
	err := workflow.ExecuteActivity(fetchCtx, FetchSummaryForEnrichActivityName, input).Get(ctx, &fetchResult)
	if err != nil {
		return fmt.Errorf("fetch summary: %w", err)
	}

	enrichAO := workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Minute,
		HeartbeatTimeout:    5 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}
	enrichCtx := workflow.WithActivityOptions(ctx, enrichAO)

	// Track the latest summary file and web sources for persist
	var summaryFile string
	var webSourcesFile string

	// Stage 2a: Web enrichment (optional)
	currentMarkdown := fetchResult.SummaryMarkdown
	if input.WebEnrichmentEnabled {
		var webOut RunWebEnricherOutput
		err = workflow.ExecuteActivity(enrichCtx, RunWebEnricherActivityName, RunWebEnricherInput{
			SummaryMarkdown: fetchResult.SummaryMarkdown,
			RunID:           input.RunID,
		}).Get(ctx, &webOut)
		if err != nil {
			return fmt.Errorf("run web enricher: %w", err)
		}
		summaryFile = webOut.SummaryFile
		webSourcesFile = webOut.WebSourcesFile
		currentMarkdown = webOut.EnrichedMarkdown
	}

	// Stage 2b: NKOD enrichment (optional)
	if input.NkodEnrichmentEnabled {
		var nkodOut RunNkodEnricherOutput
		err = workflow.ExecuteActivity(enrichCtx, RunNkodEnricherActivityName, RunNkodEnricherInput{
			SummaryMarkdown: currentMarkdown,
			RunID:           input.RunID,
			WorkspacePath:   fetchResult.WorkspacePath,
		}).Get(ctx, &nkodOut)
		if err != nil {
			return fmt.Errorf("run nkod enricher: %w", err)
		}
		summaryFile = nkodOut.SummaryFile
	}

	// Stage 3: Persist enriched results
	persistAO := workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}
	persistCtx := workflow.WithActivityOptions(ctx, persistAO)

	err = workflow.ExecuteActivity(persistCtx, PersistEnrichResultsActivityName, PersistEnrichInput{
		SummaryFile:    summaryFile,
		WebSourcesFile: webSourcesFile,
		SessionID:      fetchResult.SessionID,
		RunID:          input.RunID,
	}).Get(ctx, nil)
	if err != nil {
		return fmt.Errorf("persist enrich results: %w", err)
	}

	return nil
}

// --- Activity implementations ---

func (a *SummaryActivities) FetchSummaryForEnrich(ctx context.Context, input EnrichWorkflowInput) (*FetchSummaryResult, error) {
	_ = a.Queries.MarkSummaryRunRunning(ctx, input.RunID)
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:           input.RunID,
		CurrentStage: ptrStr("fetch_summary"),
	})

	row, err := a.Queries.GetSummaryByID(ctx, input.SummaryID)
	if err != nil {
		return nil, fmt.Errorf("get summary %d: %w", input.SummaryID, err)
	}

	// Create workspace directory
	wsDir := filepath.Join(a.SummarizerRunner.WorkRoot, fmt.Sprintf("enrich-%s", input.RunID))
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create workspace: %w", err)
	}

	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:           input.RunID,
		CurrentStage: ptrStr("enrich"),
	})

	return &FetchSummaryResult{
		WorkspacePath:   wsDir,
		SummaryMarkdown: row.ContentMarkdown,
		SessionID:       row.SessionID,
		SessionNumber:   row.SessionNumber,
		TermNumber:      row.TermNumber,
	}, nil
}

func (a *SummaryActivities) RunWebEnricher(ctx context.Context, input RunWebEnricherInput) (*RunWebEnricherOutput, error) {
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:           input.RunID,
		CurrentStage: ptrStr("web_enrich"),
	})

	jobID := fmt.Sprintf("web-enrich-%s", input.RunID)

	result, err := a.SummarizerRunner.RunWithInput(ctx, jobID, map[string]any{
		"job_type":         "web_enrich",
		"summary_markdown": input.SummaryMarkdown,
	}, func() { activity.RecordHeartbeat(ctx, "web-enriching") })
	if err != nil {
		return nil, fmt.Errorf("run web enricher: %w", err)
	}
	if result.Status != "completed" {
		return nil, fmt.Errorf("web enricher failed: %s", result.Error)
	}

	summaryFile := filepath.Join(result.OutDir, "summary.md")
	webSourcesFile := filepath.Join(result.OutDir, "web_sources.json")

	// Read enriched markdown to pass to next stage
	enrichedMD, err := os.ReadFile(summaryFile)
	if err != nil {
		return nil, fmt.Errorf("read enriched summary: %w", err)
	}

	var webSrc string
	if _, err := os.Stat(webSourcesFile); err == nil {
		webSrc = webSourcesFile
	}

	return &RunWebEnricherOutput{
		SummaryFile:      summaryFile,
		WebSourcesFile:   webSrc,
		EnrichedMarkdown: string(enrichedMD),
	}, nil
}

func (a *SummaryActivities) RunNkodEnricher(ctx context.Context, input RunNkodEnricherInput) (*RunNkodEnricherOutput, error) {
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:           input.RunID,
		CurrentStage: ptrStr("nkod_enrich"),
	})

	jobID := fmt.Sprintf("nkod-enrich-%s", input.RunID)

	result, err := a.SummarizerRunner.RunWithInput(ctx, jobID, map[string]any{
		"job_type":         "nkod_enrich",
		"summary_markdown": input.SummaryMarkdown,
		"workspace":        input.WorkspacePath,
	}, func() { activity.RecordHeartbeat(ctx, "nkod-enriching") })
	if err != nil {
		return nil, fmt.Errorf("run nkod enricher: %w", err)
	}
	if result.Status != "completed" {
		return nil, fmt.Errorf("nkod enricher failed: %s", result.Error)
	}

	summaryFile := filepath.Join(result.OutDir, "summary.md")
	nkodSourcesFile := filepath.Join(result.OutDir, "nkod_sources.json")

	var nkodSrc string
	if _, err := os.Stat(nkodSourcesFile); err == nil {
		nkodSrc = nkodSourcesFile
	}

	return &RunNkodEnricherOutput{
		SummaryFile:     summaryFile,
		NkodSourcesFile: nkodSrc,
	}, nil
}

func (a *SummaryActivities) PersistEnrichResults(ctx context.Context, input PersistEnrichInput) error {
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:           input.RunID,
		CurrentStage: ptrStr("persist"),
	})

	err := summary.PersistSummaryResults(
		ctx,
		a.Queries,
		"",
		input.SummaryFile,
		"",
		input.WebSourcesFile,
		input.SessionID,
		input.RunID,
		"session",
	)
	if err != nil {
		return err
	}

	_ = a.Queries.MarkSummaryRunCompleted(ctx, input.RunID)
	return nil
}
