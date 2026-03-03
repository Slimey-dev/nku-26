package workflow

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jakubdolezal/nku-26/internal/ai"
	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	SummaryTaskQueue         = "summary-task-queue"
	SummaryWorkflowIDKey     = "summary-session-"
	RunSummaryActivityName   = "run-summary-activity"
)

type SummaryWorkflowInput struct {
	TermNumber    int `json:"term_number"`
	SessionNumber int `json:"session_number"`
	RunID         string `json:"run_id"`
}

type SummaryActivities struct {
	Queries *dbsqlc.Queries
	AI      *ai.Client
}

func SummaryWorkflow(ctx workflow.Context, input SummaryWorkflowInput) error {
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			MaximumAttempts: 2,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	return workflow.ExecuteActivity(ctx, RunSummaryActivityName, input).Get(ctx, nil)
}

func (a *SummaryActivities) RunSummary(ctx context.Context, input SummaryWorkflowInput) error {
	session, err := a.Queries.GetSessionByTermAndNumber(ctx, dbsqlc.GetSessionByTermAndNumberParams{
		TermNumber:    int32(input.TermNumber),
		SessionNumber: int32(input.SessionNumber),
	})
	if err != nil {
		return fmt.Errorf("get session: %w", err)
	}

	utterances, err := a.Queries.GetUtterancesBySession(ctx, dbsqlc.GetUtterancesBySessionParams{
		TermNumber:    int32(input.TermNumber),
		SessionNumber: int32(input.SessionNumber),
		Limit:         500,
		Offset:        0,
	})
	if err != nil {
		return fmt.Errorf("get utterances: %w", err)
	}

	if len(utterances) == 0 {
		return nil
	}

	// Build text for Claude
	var sb strings.Builder
	for _, u := range utterances {
		speaker := "Neznámý"
		if u.MemberName != nil {
			speaker = *u.MemberName
		} else if u.SpeakerLabelRaw != nil {
			speaker = *u.SpeakerLabelRaw
		}
		sb.WriteString(fmt.Sprintf("[%s]: %s\n\n", speaker, truncate(u.TextClean, 500)))
	}

	summary, err := a.AI.Summarize(ctx, sb.String())
	if err != nil {
		return fmt.Errorf("ai summarize: %w", err)
	}

	version, err := a.Queries.GetNextSummaryVersion(ctx, dbsqlc.GetNextSummaryVersionParams{
		SessionID:   session.ID,
		SummaryType: "session",
		Language:    "cs",
	})
	if err != nil {
		return fmt.Errorf("get next version: %w", err)
	}

	_, err = a.Queries.CreateSummary(ctx, dbsqlc.CreateSummaryParams{
		SessionID:          session.ID,
		SummaryType:        "session",
		Language:           "cs",
		Version:            version,
		ModelName:          a.AI.Model(),
		PromptVersion:      "v1-claude",
		ContentMarkdown:    summary,
		ContentJson:        nil,
		GeneratedFromRunID: input.RunID,
	})
	if err != nil {
		return fmt.Errorf("create summary: %w", err)
	}

	return nil
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
