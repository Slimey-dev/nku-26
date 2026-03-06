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
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	SummaryTaskQueue     = "summary-task-queue"
	SummaryWorkflowIDKey = "summary-session-"

	PrepareWorkspaceActivityName        = "prepare-workspace-activity"
	SummarizeChunkActivityName          = "summarize-chunk-activity"
	MergeDaySummaryActivityName         = "merge-day-summary-activity"
	MergeSessionSummaryActivityName     = "merge-session-summary-activity"
	PersistSummaryResultsActivityName   = "persist-summary-results-activity"
	MarkSummaryRunCompletedActivityName = "mark-summary-run-completed-activity"
)

type SummaryWorkflowInput struct {
	TermNumber    int    `json:"term_number"`
	SessionNumber int    `json:"session_number"`
	RunID         string `json:"run_id"`
	Mode          string `json:"mode"` // "full" or "test"
}

// WorkspaceResult is returned by PrepareWorkspace to the workflow.
type WorkspaceResult struct {
	WorkspacePath string              `json:"workspace_path"`
	Chunks        []summary.ChunkInfo `json:"chunks"`
	SessionID     int64               `json:"session_id"`
}
type SummarizeChunkInput struct {
	WorkspacePath string `json:"workspace_path"`
	ChunkFile     string `json:"chunk_file"`
	RunID         string `json:"run_id"`
}

// SummarizeChunkOutput is the output of a chunk summarization.
type SummarizeChunkOutput struct {
	SummaryFile string `json:"summary_file"` // relative path in workspace
}

// MergeDayInput is the input for merging chunk summaries into a day summary.
type MergeDayInput struct {
	WorkspacePath  string   `json:"workspace_path"`
	DayDir         string   `json:"day_dir"`
	ChunkSummaries []string `json:"chunk_summaries"` // relative paths
	RunID          string   `json:"run_id"`
}

// MergeDayOutput is the output of a day merge.
type MergeDayOutput struct {
	DaySummaryFile string `json:"day_summary_file"`
}

// MergeSessionInput is the input for merging day summaries into a session summary.
type MergeSessionInput struct {
	WorkspacePath string   `json:"workspace_path"`
	DaySummaries  []string `json:"day_summaries"` // relative paths
	RunID         string   `json:"run_id"`
}

// MergeSessionOutput is the output of the session merge.
type MergeSessionOutput struct {
	SessionSummaryFile string `json:"session_summary_file"`
}

// PersistResultsInput is the input for persisting final results to DB.
type PersistResultsInput struct {
	WorkspacePath string `json:"workspace_path"`
	SummaryFile   string `json:"summary_file"` // absolute path to final summary JSON
	SessionID     int64  `json:"session_id"`
	RunID         string `json:"run_id"`
}

type SummaryActivities struct {
	Queries          *dbsqlc.Queries
	SummarizerRunner jobs.Runner
}

// SummaryWorkflow orchestrates the multi-stage summarization pipeline:
// 1. PrepareWorkspace — export DB data to chunk files
// 2. SummarizeChunks — fan-out, one activity per chunk (parallel)
// 3. MergeDaySummaries — merge per day (parallel per day)
// 4. MergeSessionSummary — final merge
// 5. PersistResults — store in DB with references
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

	// Determine chunks to process (test mode = first chunk only)
	chunksToProcess := wsResult.Chunks
	if input.Mode == "test" && len(chunksToProcess) > 1 {
		chunksToProcess = chunksToProcess[:1]
	}

	// Stage 2: Summarize each chunk in parallel (fan-out)
	chunkAO := workflow.ActivityOptions{
		StartToCloseTimeout: 15 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}
	chunkCtx := workflow.WithActivityOptions(ctx, chunkAO)

	chunkFutures := make([]workflow.Future, len(chunksToProcess))
	for i, chunk := range chunksToProcess {
		chunkFutures[i] = workflow.ExecuteActivity(chunkCtx, SummarizeChunkActivityName, SummarizeChunkInput{
			WorkspacePath: wsResult.WorkspacePath,
			ChunkFile:     chunk.File,
			RunID:         input.RunID,
		})
	}

	// Collect chunk results, grouped by day
	type dayChunkResults struct {
		dayDir    string
		summaries []string
	}
	dayMap := map[int]*dayChunkResults{}
	for i, f := range chunkFutures {
		var out SummarizeChunkOutput
		if err := f.Get(ctx, &out); err != nil {
			return fmt.Errorf("summarize chunk %s: %w", chunksToProcess[i].File, err)
		}
		dayOrd := chunksToProcess[i].DayOrder
		if _, ok := dayMap[dayOrd]; !ok {
			dayMap[dayOrd] = &dayChunkResults{
				dayDir: fmt.Sprintf("day_%d", dayOrd),
			}
		}
		dayMap[dayOrd].summaries = append(dayMap[dayOrd].summaries, out.SummaryFile)
	}

	// Stage 3: Merge day summaries (parallel per day)
	mergeAO := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}
	mergeCtx := workflow.WithActivityOptions(ctx, mergeAO)

	// In test mode, skip merge + persist stages — mark completed and return.
	if input.Mode == "test" {
		_ = workflow.ExecuteActivity(
			workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
				StartToCloseTimeout: 30 * time.Second,
				RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
			}),
			MarkSummaryRunCompletedActivityName, input.RunID,
		).Get(ctx, nil)
		return nil
	}

	dayFutures := map[int]workflow.Future{}
	for dayOrd, dcr := range dayMap {
		dayFutures[dayOrd] = workflow.ExecuteActivity(mergeCtx, MergeDaySummaryActivityName, MergeDayInput{
			WorkspacePath:  wsResult.WorkspacePath,
			DayDir:         dcr.dayDir,
			ChunkSummaries: dcr.summaries,
			RunID:          input.RunID,
		})
	}

	var daySummaryFiles []string
	for _, f := range dayFutures {
		var out MergeDayOutput
		if err := f.Get(ctx, &out); err != nil {
			return fmt.Errorf("merge day summary: %w", err)
		}
		daySummaryFiles = append(daySummaryFiles, out.DaySummaryFile)
	}

	// Stage 4: Merge session summary
	var sessionOut MergeSessionOutput
	err = workflow.ExecuteActivity(mergeCtx, MergeSessionSummaryActivityName, MergeSessionInput{
		WorkspacePath: wsResult.WorkspacePath,
		DaySummaries:  daySummaryFiles,
		RunID:         input.RunID,
	}).Get(ctx, &sessionOut)
	if err != nil {
		return fmt.Errorf("merge session summary: %w", err)
	}

	// Stage 5: Persist results
	persistAO := workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	}
	persistCtx := workflow.WithActivityOptions(ctx, persistAO)

	err = workflow.ExecuteActivity(persistCtx, PersistSummaryResultsActivityName, PersistResultsInput{
		WorkspacePath: wsResult.WorkspacePath,
		SummaryFile:   sessionOut.SessionSummaryFile,
		SessionID:     wsResult.SessionID,
		RunID:         input.RunID,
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

	wsResult, err := summary.PrepareWorkspace(
		ctx,
		a.Queries,
		a.SummarizerRunner.WorkRoot,
		fmt.Sprintf("summary-%d-%d-%s", input.TermNumber, input.SessionNumber, input.RunID),
		input.TermNumber,
		input.SessionNumber,
	)
	if err != nil {
		return nil, err
	}

	// Update total_chunks + stage after workspace is prepared
	nChunks := int32(len(wsResult.Chunks))
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:              input.RunID,
		CurrentStage:    ptrStr("summarize_chunks"),
		TotalChunks:     &nChunks,
		CompletedChunks: 0,
	})

	return &WorkspaceResult{
		WorkspacePath: wsResult.WorkspacePath,
		Chunks:        wsResult.Chunks,
		SessionID:     wsResult.SessionID,
	}, nil
}

func (a *SummaryActivities) SummarizeChunk(ctx context.Context, input SummarizeChunkInput) (*SummarizeChunkOutput, error) {
	jobID := fmt.Sprintf("sc-%s", filepath.Base(input.ChunkFile))

	result, err := a.SummarizerRunner.RunWithInput(ctx, jobID, map[string]any{
		"job_type":   "summary_chunk",
		"workspace":  input.WorkspacePath,
		"chunk_file": input.ChunkFile,
	})
	if err != nil {
		return nil, fmt.Errorf("run summarize chunk: %w", err)
	}
	if result.Status != "completed" {
		return nil, fmt.Errorf("summarize chunk failed: %s", result.Error)
	}

	// The summarizer writes chunk_summary.json in its output dir.
	// Copy it to workspace for access by merge stages.
	summaryRelPath := filepath.Join(filepath.Dir(input.ChunkFile),
		filenameWithoutExt(filepath.Base(input.ChunkFile))+"_summary.json")
	src := filepath.Join(result.OutDir, "chunk_summary.json")
	dst := filepath.Join(input.WorkspacePath, summaryRelPath)
	if err := copyFile(src, dst); err != nil {
		return nil, fmt.Errorf("copy chunk summary: %w", err)
	}

	_ = a.Queries.IncrementSummaryRunChunks(ctx, input.RunID)

	return &SummarizeChunkOutput{SummaryFile: summaryRelPath}, nil
}

func (a *SummaryActivities) MergeDaySummary(ctx context.Context, input MergeDayInput) (*MergeDayOutput, error) {
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:           input.RunID,
		CurrentStage: ptrStr("merge_days"),
	})

	jobID := fmt.Sprintf("sd-%s", input.DayDir)

	result, err := a.SummarizerRunner.RunWithInput(ctx, jobID, map[string]any{
		"job_type":        "summary_day_merge",
		"workspace":       input.WorkspacePath,
		"day_dir":         input.DayDir,
		"chunk_summaries": input.ChunkSummaries,
	})
	if err != nil {
		return nil, fmt.Errorf("run merge day: %w", err)
	}
	if result.Status != "completed" {
		return nil, fmt.Errorf("merge day failed: %s", result.Error)
	}

	summaryRelPath := filepath.Join(input.DayDir, "day_summary.json")
	src := filepath.Join(result.OutDir, "day_summary.json")
	dst := filepath.Join(input.WorkspacePath, summaryRelPath)
	if err := copyFile(src, dst); err != nil {
		return nil, fmt.Errorf("copy day summary: %w", err)
	}

	return &MergeDayOutput{DaySummaryFile: summaryRelPath}, nil
}

func (a *SummaryActivities) MergeSessionSummary(ctx context.Context, input MergeSessionInput) (*MergeSessionOutput, error) {
	_ = a.Queries.UpdateSummaryRunStage(ctx, dbsqlc.UpdateSummaryRunStageParams{
		ID:           input.RunID,
		CurrentStage: ptrStr("merge_session"),
	})

	jobID := "ss-session"

	result, err := a.SummarizerRunner.RunWithInput(ctx, jobID, map[string]any{
		"job_type":      "summary_session_merge",
		"workspace":     input.WorkspacePath,
		"day_summaries": input.DaySummaries,
	})
	if err != nil {
		return nil, fmt.Errorf("run merge session: %w", err)
	}
	if result.Status != "completed" {
		return nil, fmt.Errorf("merge session failed: %s", result.Error)
	}

	summaryAbsPath := filepath.Join(result.OutDir, "session_summary.json")
	// Also copy into workspace for consistency
	dst := filepath.Join(input.WorkspacePath, "session_summary.json")
	if err := copyFile(summaryAbsPath, dst); err != nil {
		return nil, fmt.Errorf("copy session summary: %w", err)
	}

	return &MergeSessionOutput{SessionSummaryFile: dst}, nil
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

func filenameWithoutExt(name string) string {
	ext := filepath.Ext(name)
	return name[:len(name)-len(ext)]
}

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
