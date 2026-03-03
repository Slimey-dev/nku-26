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
	OutDir     string `json:"out_dir,omitempty"`
}

type Runner struct {
	Image    string
	WorkRoot string
}

func (r Runner) Run(ctx context.Context, jobID string) (Result, error) {
	return r.RunWithInput(ctx, jobID, nil)
}

func (r Runner) RunWithInput(ctx context.Context, jobID string, input map[string]any) (Result, error) {
	workDir := filepath.Join(r.WorkRoot, jobID, "work")
	outDir := filepath.Join(r.WorkRoot, jobID, "out")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return Result{}, err
	}

	if input != nil {
		payload, err := json.MarshalIndent(input, "", "  ")
		if err != nil {
			return Result{}, err
		}
		if err := os.WriteFile(filepath.Join(workDir, "input.json"), payload, 0o644); err != nil {
			return Result{}, err
		}
	}

	// Determine entrypoint script based on job_type
	script := "/app/src/analysis.py"
	if input != nil {
		if jt, ok := input["job_type"].(string); ok {
			switch jt {
			case "fact_check":
				script = "/app/src/fact_check.py"
			case "dataset_lookup":
				script = "/app/src/dataset_lookup.py"
			}
		}
	}

	cmd := exec.CommandContext(ctx, "docker", "run", "--rm",
		"--memory=512m",
		"--cpus=1",
		"-v", fmt.Sprintf("%s:/work", workDir),
		"-v", fmt.Sprintf("%s:/out", outDir),
		r.Image,
		"python", script, "--input", "/work", "--output", "/out",
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return Result{Status: "failed", Error: err.Error(), OutDir: outDir}, nil
	}

	reportPath := filepath.Join(outDir, "report.json")
	b, err := os.ReadFile(reportPath)
	if err != nil {
		return Result{Status: "failed", Error: "report.json missing", OutDir: outDir}, nil
	}

	var payload map[string]any
	if err := json.Unmarshal(b, &payload); err != nil {
		return Result{Status: "failed", Error: "invalid report.json", OutDir: outDir}, nil
	}

	return Result{Status: "completed", ResultPath: reportPath, OutDir: outDir}, nil
}
