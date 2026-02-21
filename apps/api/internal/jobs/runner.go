package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type Result struct {
	Status     string `json:"status"`
	ResultPath string `json:"result_path,omitempty"`
	Error      string `json:"error,omitempty"`
}

type Runner struct {
	Image    string
	WorkRoot string
}

func (r Runner) Run(ctx context.Context, jobID string) (Result, error) {
	workDir := filepath.Join(r.WorkRoot, jobID, "work")
	outDir := filepath.Join(r.WorkRoot, jobID, "out")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return Result{}, err
	}

	cmd := exec.CommandContext(ctx, "docker", "run", "--rm",
		"-v", fmt.Sprintf("%s:/work", workDir),
		"-v", fmt.Sprintf("%s:/out", outDir),
		r.Image,
		"python", "/app/src/analysis.py", "--input", "/work", "--output", "/out",
	)
	if err := cmd.Run(); err != nil {
		return Result{Status: "failed", Error: err.Error()}, nil
	}

	reportPath := filepath.Join(outDir, "report.json")
	b, err := os.ReadFile(reportPath)
	if err != nil {
		return Result{Status: "failed", Error: "report.json missing"}, nil
	}

	var payload map[string]any
	if err := json.Unmarshal(b, &payload); err != nil {
		return Result{Status: "failed", Error: "invalid report.json"}, nil
	}

	return Result{Status: "completed", ResultPath: reportPath}, nil
}
