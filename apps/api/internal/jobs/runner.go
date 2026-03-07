package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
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

// HeartbeatFunc is called periodically while a container is running.
type HeartbeatFunc func()

func (r Runner) Run(ctx context.Context, jobID string) (Result, error) {
	return r.RunWithInput(ctx, jobID, nil, nil)
}

func (r Runner) RunWithInput(ctx context.Context, jobID string, input map[string]any, heartbeat HeartbeatFunc) (Result, error) {
	workDir := filepath.Join(r.WorkRoot, jobID, "work")
	outDir := filepath.Join(r.WorkRoot, jobID, "out")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return Result{}, err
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
			case "summarize_session", "web_enrich", "nkod_enrich":
				script = "/app/src/cli.py"
			}
		}
	}

	// Build docker run args
	args := []string{"run", "--rm",
		"--memory=512m",
		"--cpus=1",
		"-v", fmt.Sprintf("%s:/work", workDir),
		"-v", fmt.Sprintf("%s:/out", outDir),
	}
	// Mount workspace directory for summarizer jobs (read-only)
	if input != nil {
		if ws, ok := input["workspace"].(string); ok && ws != "" {
			args = append(args, "-v", fmt.Sprintf("%s:/workspace", ws))
			// Rewrite workspace path in input to container mount point
			input["workspace"] = "/workspace"
		}
	}
	// Pass ANTHROPIC_API_KEY to summarizer containers
	if apiKey := os.Getenv("ANTHROPIC_API_KEY"); apiKey != "" {
		args = append(args, "-e", "ANTHROPIC_API_KEY")
	}

	// Write input.json after any path rewrites
	if input != nil {
		payload, err := json.MarshalIndent(input, "", "  ")
		if err != nil {
			return Result{}, err
		}
		if err := os.WriteFile(filepath.Join(workDir, "input.json"), payload, 0o644); err != nil {
			return Result{}, err
		}
	}

	args = append(args, r.Image, "python", script, "--input", "/work", "--output", "/out")

	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()

	// Start process and heartbeat while waiting
	if err := cmd.Start(); err != nil {
		return Result{Status: "failed", Error: err.Error(), OutDir: outDir}, nil
	}

	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	var processErr error
outer:
	for {
		select {
		case err := <-waitCh:
			processErr = err
			break outer
		case <-ticker.C:
			if heartbeat != nil {
				heartbeat()
			}
		case <-ctx.Done():
			return Result{Status: "failed", Error: ctx.Err().Error(), OutDir: outDir}, nil
		}
	}

	// Always try to read report.json for a detailed error, even on non-zero exit
	reportPath := filepath.Join(outDir, "report.json")
	b, readErr := os.ReadFile(reportPath)
	if readErr == nil {
		var payload map[string]any
		if json.Unmarshal(b, &payload) == nil {
			if errMsg, _ := payload["error"].(string); errMsg != "" {
				return Result{Status: "failed", Error: errMsg, OutDir: outDir}, nil
			}
			if processErr == nil {
				return Result{Status: "completed", ResultPath: reportPath, OutDir: outDir}, nil
			}
		}
	}

	if processErr != nil {
		return Result{Status: "failed", Error: processErr.Error(), OutDir: outDir}, nil
	}

	return Result{Status: "completed", ResultPath: reportPath, OutDir: outDir}, nil
}
