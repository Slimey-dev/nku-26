package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jakubdolezal/nku-26/internal/ai"
	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
	"github.com/jakubdolezal/nku-26/internal/jobs"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	FactCheckTaskQueue         = "factcheck-task-queue"
	FactCheckWorkflowIDKey     = "factcheck-"
	RunFactCheckActivityName   = "run-factcheck-activity"
)

type FactCheckWorkflowInput struct {
	TermNumber    int    `json:"term_number"`
	SessionNumber int    `json:"session_number"`
	UtteranceID   int64  `json:"utterance_id"`
	ClaimText     string `json:"claim_text,omitempty"` // optional: if empty, extract from utterance
}

type FactCheckActivities struct {
	Queries *dbsqlc.Queries
	AI      *ai.Client
	Runner  jobs.Runner
}

func FactCheckWorkflow(ctx workflow.Context, input FactCheckWorkflowInput) error {
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 15 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			MaximumAttempts: 2,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	return workflow.ExecuteActivity(ctx, RunFactCheckActivityName, input).Get(ctx, nil)
}

func (a *FactCheckActivities) RunFactCheck(ctx context.Context, input FactCheckWorkflowInput) error {
	session, err := a.Queries.GetSessionByTermAndNumber(ctx, dbsqlc.GetSessionByTermAndNumberParams{
		TermNumber:    int32(input.TermNumber),
		SessionNumber: int32(input.SessionNumber),
	})
	if err != nil {
		return fmt.Errorf("get session: %w", err)
	}

	// Get claims to check
	var claims []string
	if input.ClaimText != "" {
		claims = []string{input.ClaimText}
	} else {
		// Get utterance text and extract claims via AI
		utterances, err := a.Queries.GetUtterancesBySession(ctx, dbsqlc.GetUtterancesBySessionParams{
			TermNumber:    int32(input.TermNumber),
			SessionNumber: int32(input.SessionNumber),
			Limit:         1,
			Offset:        0,
		})
		if err != nil || len(utterances) == 0 {
			return fmt.Errorf("utterance not found")
		}
		claims, err = a.AI.ExtractClaims(ctx, utterances[0].TextClean)
		if err != nil {
			return fmt.Errorf("extract claims: %w", err)
		}
	}

	if len(claims) == 0 {
		return nil
	}

	for _, claim := range claims {
		// Spawn container to look up data for this claim
		jobID := fmt.Sprintf("fc-%d-%d", time.Now().UnixNano(), input.UtteranceID)
		res, err := a.Runner.RunWithInput(ctx, jobID, map[string]any{
			"job_type": "fact_check",
			"claim":    claim,
		})

		evidence := ""
		if err == nil && res.Status == "completed" {
			if b, readErr := readReport(res.OutDir); readErr == nil {
				evidence = string(b)
			}
		}

		// Let Claude verify the claim with gathered evidence
		fcResult, err := a.AI.VerifyClaim(ctx, claim, evidence)
		if err != nil {
			// Store as unverifiable if AI fails
			fcResult = &ai.VerifyResult{
				Verdict:     "unverifiable",
				Explanation: fmt.Sprintf("Nepodařilo se ověřit: %v", err),
			}
		}

		sourcesJSON, _ := json.Marshal(fcResult.Sources)
		utteranceID := &input.UtteranceID
		if input.UtteranceID == 0 {
			utteranceID = nil
		}

		_, _ = a.Queries.CreateFactCheck(ctx, dbsqlc.CreateFactCheckParams{
			UtteranceID: utteranceID,
			SessionID:   session.ID,
			ClaimText:   claim,
			Verdict:     fcResult.Verdict,
			Explanation: fcResult.Explanation,
			Sources:     sourcesJSON,
			Model:       a.AI.Model(),
		})
	}

	return nil
}

func readReport(outDir string) ([]byte, error) {
	return json.Marshal(outDir) // simplified - read report.json in real impl
}
