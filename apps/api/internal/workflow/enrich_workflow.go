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
	RunEnricherActivityName           = "run-enricher-activity"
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

// RunEnricherInput is the input for the enrichment Docker job.
type RunEnricherInput struct {
	SummaryMarkdown       string `json:"summary_markdown"`
	RunID                 string `json:"run_id"`
	WorkspacePath         string `json:"workspace_path"`
	WebEnrichmentEnabled  bool   `json:"web_enrichment_enabled"`
	NkodEnrichmentEnabled bool   `json:"nkod_enrichment_enabled"`
}

// RunEnricherOutput is the output of the enricher.
type RunEnricherOutput struct {
	SummaryFile    string `json:"summary_file"`
	WebSourcesFile string `json:"web_sources_file"`
}

// PersistEnrichInput is the input for persisting enrichment results.
type PersistEnrichInput struct {
	SummaryFile    string `json:"summary_file"`
	WebSourcesFile string `json:"web_sources_file"`
	SessionID      int64  `json:"session_id"`
	RunID          string `json:"run_id"`
}

// EnrichSummaryWorkflow runs web-search enrichment on an existing summary.
// 1. FetchSummaryForEnrich — read summary from DB
// 2. RunEnricher — run enrichment Docker container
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

	// Stage 2: Run enricher
	enrichAO := workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Minute,
		HeartbeatTimeout:    5 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}
	enrichCtx := workflow.WithActivityOptions(ctx, enrichAO)

	var enrichOut RunEnricherOutput
	err = workflow.ExecuteActivity(enrichCtx, RunEnricherActivityName, RunEnricherInput{
		SummaryMarkdown:       fetchResult.SummaryMarkdown,
		RunID:                 input.RunID,
		WorkspacePath:         fetchResult.WorkspacePath,
		WebEnrichmentEnabled:  input.WebEnrichmentEnabled,
		NkodEnrichmentEnabled: input.NkodEnrichmentEnabled,
	}).Get(ctx, &enrichOut)
	if err != nil {
		return fmt.Errorf("run enricher: %w", err)
	}

	// Stage 3: Persist enriched results
	persistAO := workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}
	persistCtx := workflow.WithActivityOptions(ctx, persistAO)

	err = workflow.ExecuteActivity(persistCtx, PersistEnrichResultsActivityName, PersistEnrichInput{
		SummaryFile:    enrichOut.SummaryFile,
		WebSourcesFile: enrichOut.WebSourcesFile,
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

func (a *SummaryActivities) RunEnricher(ctx context.Context, input RunEnricherInput) (*RunEnricherOutput, error) {
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:           input.RunID,
		CurrentStage: ptrStr("enrich"),
	})

	jobID := fmt.Sprintf("enrich-%s", input.RunID)

	result, err := a.SummarizerRunner.RunWithInput(ctx, jobID, map[string]any{
		"job_type":                "enrich_summary",
		"summary_markdown":        input.SummaryMarkdown,
		"workspace":               input.WorkspacePath,
		"web_enrichment_enabled":  input.WebEnrichmentEnabled,
		"nkod_enrichment_enabled": input.NkodEnrichmentEnabled,
	}, func() { activity.RecordHeartbeat(ctx, "enriching") })
	if err != nil {
		return nil, fmt.Errorf("run enricher: %w", err)
	}
	if result.Status != "completed" {
		return nil, fmt.Errorf("enricher failed: %s", result.Error)
	}

	summaryFile := filepath.Join(result.OutDir, "summary.md")
	webSourcesFile := filepath.Join(result.OutDir, "web_sources.json")

	// web_sources.json is optional
	var webSrc string
	if _, err := os.Stat(webSourcesFile); err == nil {
		webSrc = webSourcesFile
	}

	return &RunEnricherOutput{
		SummaryFile:    summaryFile,
		WebSourcesFile: webSrc,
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
