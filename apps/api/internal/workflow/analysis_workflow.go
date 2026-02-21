package workflow

import "go.temporal.io/sdk/workflow"

func AnalysisWorkflow(ctx workflow.Context, jobID string) (string, error) {
	return jobID, nil
}
