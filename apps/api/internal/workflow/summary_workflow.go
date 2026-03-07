package workflow

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
	"github.com/jakubdolezal/nku-26/internal/jobs"
	"github.com/jakubdolezal/nku-26/internal/summary"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	SummaryTaskQueue     = "summary-task-queue"
	SummaryWorkflowIDKey = "summary-session-"

	PrepareWorkspaceActivityName        = "prepare-workspace-activity"
	RunSummarizerActivityName           = "run-summarizer-activity"
	PersistSummaryResultsActivityName   = "persist-summary-results-activity"
	MarkSummaryRunCompletedActivityName = "mark-summary-run-completed-activity"
)

type SummaryWorkflowInput struct {
	TermNumber           int    `json:"term_number"`
	SessionNumber        int    `json:"session_number"`
	RunID                string `json:"run_id"`
	Mode                 string `json:"mode"` // "full" or "test"
	WebEnrichmentEnabled bool   `json:"web_enrichment_enabled"`
}

// WorkspaceResult is returned by PrepareWorkspace to the workflow.
type WorkspaceResult struct {
	WorkspacePath string              `json:"workspace_path"`
	Chunks        []summary.ChunkInfo `json:"chunks"`
	SessionID     int64               `json:"session_id"`
}

// RunSummarizerInput is the input for the single summarizer agent activity.
type RunSummarizerInput struct {
	WorkspacePath        string `json:"workspace_path"`
	RunID                string `json:"run_id"`
	WebEnrichmentEnabled bool   `json:"web_enrichment_enabled"`
}

// RunSummarizerOutput is the output of the summarizer agent.
type RunSummarizerOutput struct {
	SummaryFile    string `json:"summary_file"`     // absolute path to summary.md
	BriefingsFile  string `json:"briefings_file"`   // absolute path to briefings.json
	WebSourcesFile string `json:"web_sources_file"` // absolute path to web_sources.json
}

// PersistResultsInput is the input for persisting final results to DB.
type PersistResultsInput struct {
	WorkspacePath  string `json:"workspace_path"`
	SummaryFile    string `json:"summary_file"`     // absolute path to summary.md
	BriefingsFile  string `json:"briefings_file"`   // absolute path to briefings.json
	WebSourcesFile string `json:"web_sources_file"` // absolute path to web_sources.json
	SessionID      int64  `json:"session_id"`
	RunID          string `json:"run_id"`
}

type SummaryActivities struct {
	Queries          *dbsqlc.Queries
	SummarizerRunner jobs.Runner
}

// SummaryWorkflow orchestrates the 3-stage summarization pipeline:
// 1. PrepareWorkspace — export DB data to chunk files
// 2. RunSummarizer — single Claude agent with compaction builds summary.md
// 3. PersistResults — store markdown + extracted references in DB
func SummaryWorkflow(ctx workflow.Context, input SummaryWorkflowInput) error {
	// Stage 1: Prepare workspace
	prepareAO := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}
	prepareCtx := workflow.WithActivityOptions(ctx, prepareAO)

	var wsResult WorkspaceResult
	err := workflow.ExecuteActivity(prepareCtx, PrepareWorkspaceActivityName, input).Get(ctx, &wsResult)
	if err != nil {
		return fmt.Errorf("prepare workspace: %w", err)
	}

	if len(wsResult.Chunks) == 0 {
		return nil // nothing to summarize
	}

	// Stage 2: Run summarizer agent (single long-running activity)
	summarizerAO := workflow.ActivityOptions{
		StartToCloseTimeout: 45 * time.Minute,
		HeartbeatTimeout:    5 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}
	summarizerCtx := workflow.WithActivityOptions(ctx, summarizerAO)

	var summarizerOut RunSummarizerOutput
	err = workflow.ExecuteActivity(summarizerCtx, RunSummarizerActivityName, RunSummarizerInput{
		WorkspacePath:        wsResult.WorkspacePath,
		RunID:                input.RunID,
		WebEnrichmentEnabled: input.WebEnrichmentEnabled,
	}).Get(ctx, &summarizerOut)
	if err != nil {
		return fmt.Errorf("run summarizer: %w", err)
	}

	// Stage 3: Persist results
	persistAO := workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}
	persistCtx := workflow.WithActivityOptions(ctx, persistAO)

	err = workflow.ExecuteActivity(persistCtx, PersistSummaryResultsActivityName, PersistResultsInput{
		WorkspacePath:  wsResult.WorkspacePath,
		SummaryFile:    summarizerOut.SummaryFile,
		BriefingsFile:  summarizerOut.BriefingsFile,
		WebSourcesFile: summarizerOut.WebSourcesFile,
		SessionID:      wsResult.SessionID,
		RunID:          input.RunID,
	}).Get(ctx, nil)
	if err != nil {
		return fmt.Errorf("persist results: %w", err)
	}

	return nil
}

// --- Activity implementations ---

func (a *SummaryActivities) PrepareWorkspace(ctx context.Context, input SummaryWorkflowInput) (*WorkspaceResult, error) {
	_ = a.Queries.MarkSummaryRunRunning(ctx, input.RunID)
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:              input.RunID,
		CurrentStage:    ptrStr("prepare_workspace"),
		TotalChunks:     nil,
		CompletedChunks: 0,
	})

	maxChunks := 0
	if input.Mode == "test" {
		maxChunks = 3
	}

	wsResult, err := summary.PrepareWorkspace(
		ctx,
		a.Queries,
		a.SummarizerRunner.WorkRoot,
		fmt.Sprintf("summary-%d-%d-%s", input.TermNumber, input.SessionNumber, input.RunID),
		input.TermNumber,
		input.SessionNumber,
		maxChunks,
	)
	if err != nil {
		return nil, err
	}

	nChunks := int32(len(wsResult.Chunks))
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:              input.RunID,
		CurrentStage:    ptrStr("summarize"),
		TotalChunks:     &nChunks,
		CompletedChunks: 0,
	})

	return &WorkspaceResult{
		WorkspacePath: wsResult.WorkspacePath,
		Chunks:        wsResult.Chunks,
		SessionID:     wsResult.SessionID,
	}, nil
}

func (a *SummaryActivities) RunSummarizer(ctx context.Context, input RunSummarizerInput) (*RunSummarizerOutput, error) {
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:           input.RunID,
		CurrentStage: ptrStr("summarize"),
	})

	jobID := fmt.Sprintf("summarize-%s", input.RunID)

	result, err := a.SummarizerRunner.RunWithInput(ctx, jobID, map[string]any{
		"job_type":               "summarize_session",
		"workspace":              input.WorkspacePath,
		"web_enrichment_enabled": input.WebEnrichmentEnabled,
	}, func() { activity.RecordHeartbeat(ctx, "running") })
	if err != nil {
		return nil, fmt.Errorf("run summarizer agent: %w", err)
	}
	if result.Status != "completed" {
		return nil, fmt.Errorf("summarizer agent failed: %s", result.Error)
	}

	// Copy summary.md from output dir to workspace
	src := filepath.Join(result.OutDir, "summary.md")
	dst := filepath.Join(input.WorkspacePath, "summary.md")
	if err := copyFile(src, dst); err != nil {
		return nil, fmt.Errorf("copy summary.md: %w", err)
	}

	// Copy briefings.json from output dir to workspace
	briefSrc := filepath.Join(result.OutDir, "briefings.json")
	briefDst := filepath.Join(input.WorkspacePath, "briefings.json")
	if err := copyFile(briefSrc, briefDst); err != nil {
		return nil, fmt.Errorf("copy briefings.json: %w", err)
	}

	// Copy web_sources.json from output dir to workspace (optional — may not exist)
	webSrcPath := filepath.Join(result.OutDir, "web_sources.json")
	webDstPath := filepath.Join(input.WorkspacePath, "web_sources.json")
	var webSourcesFile string
	if _, err := os.Stat(webSrcPath); err == nil {
		if err := copyFile(webSrcPath, webDstPath); err != nil {
			return nil, fmt.Errorf("copy web_sources.json: %w", err)
		}
		webSourcesFile = webDstPath
	}

	return &RunSummarizerOutput{SummaryFile: dst, BriefingsFile: briefDst, WebSourcesFile: webSourcesFile}, nil
}

func (a *SummaryActivities) PersistResults(ctx context.Context, input PersistResultsInput) error {
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:           input.RunID,
		CurrentStage: ptrStr("persist"),
	})

	err := summary.PersistSummaryResults(
		ctx,
		a.Queries,
		input.WorkspacePath,
		input.SummaryFile,
		input.BriefingsFile,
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

func (a *SummaryActivities) MarkSummaryRunCompleted(ctx context.Context, runID string) error {
	return a.Queries.MarkSummaryRunCompleted(ctx, runID)
}

// --- helpers ---

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

func ptrStr(s string) *string {
	return &s
}
