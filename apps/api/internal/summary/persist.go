package summary

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
)

// SummaryOutput is the JSON structure Claude produces.
type SummaryOutput struct {
	SummaryMarkdown string      `json:"summary_markdown"`
	Model           string      `json:"model"`
	References      []Reference `json:"references"`
}

// Reference is a single reference from Claude's summary.
type Reference struct {
	Section string      `json:"section"`
	Claim   string      `json:"claim"`
	Sources []SourceRef `json:"sources"`
}

// SourceRef points to a specific location in a chunk file.
type SourceRef struct {
	File         string `json:"file"`
	UtteranceTag string `json:"utterance_tag"`
	LineStart    int    `json:"line_start"`
	LineEnd      int    `json:"line_end"`
}

var utteranceTagRe = regexp.MustCompile(`^U(\d+)$`)

// PersistSummaryResults reads the final summary output, resolves references via the
// manifest, and persists everything to the summaries + summary_sources tables.
func PersistSummaryResults(
	ctx context.Context,
	queries *dbsqlc.Queries,
	workspacePath string,
	summaryFile string,
	sessionID int64,
	runID string,
	summaryType string,
) error {
	// Read summary output
	data, err := os.ReadFile(summaryFile)
	if err != nil {
		return fmt.Errorf("read summary file: %w", err)
	}
	var output SummaryOutput
	if err := json.Unmarshal(data, &output); err != nil {
		return fmt.Errorf("parse summary output: %w", err)
	}

	// Read manifest
	manifestPath := filepath.Join(workspacePath, "manifest.json")
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}

	// Build utterance tag → DB ID lookup from manifest
	tagToID := buildTagLookup(manifest)

	// Get next version
	version, err := queries.GetNextSummaryVersion(ctx, dbsqlc.GetNextSummaryVersionParams{
		SessionID:   sessionID,
		SummaryType: summaryType,
		Language:    "cs",
	})
	if err != nil {
		return fmt.Errorf("get next version: %w", err)
	}

	model := output.Model
	if model == "" {
		model = "claude-sonnet-4-20250514"
	}

	// Create summary record
	summaryID, err := queries.CreateSummary(ctx, dbsqlc.CreateSummaryParams{
		SessionID:          sessionID,
		SummaryType:        summaryType,
		Language:           "cs",
		Version:            version,
		ModelName:          model,
		PromptVersion:      "v2-agent-chunked",
		ContentMarkdown:    output.SummaryMarkdown,
		ContentJson:        data, // store full output as JSON for reference chain
		GeneratedFromRunID: runID,
	})
	if err != nil {
		return fmt.Errorf("create summary: %w", err)
	}

	// Create summary_sources from resolved references
	seen := map[int64]bool{}
	for _, ref := range output.References {
		for _, src := range ref.Sources {
			utteranceID, ok := resolveTag(src.UtteranceTag, tagToID)
			if !ok {
				continue
			}
			if seen[utteranceID] {
				continue
			}
			seen[utteranceID] = true

			if err := queries.CreateSummarySource(ctx, dbsqlc.CreateSummarySourceParams{
				SummaryID:  summaryID,
				SourceType: "utterance",
				SourceID:   utteranceID,
			}); err != nil {
				return fmt.Errorf("create summary source for U%d: %w", utteranceID, err)
			}
		}
	}

	return nil
}

// buildTagLookup creates a map from "U{id}" tag to utterance database ID.
func buildTagLookup(manifest Manifest) map[string]int64 {
	lookup := make(map[string]int64)
	for _, mf := range manifest.Files {
		for _, entry := range mf.Entries {
			if entry.Type == "utterance" {
				tag := fmt.Sprintf("U%d", entry.ID)
				lookup[tag] = entry.ID
			}
		}
	}
	return lookup
}

// resolveTag resolves a "U{id}" or "{id}" tag to a database utterance ID.
func resolveTag(tag string, lookup map[string]int64) (int64, bool) {
	// Try direct lookup
	if id, ok := lookup[tag]; ok {
		return id, true
	}
	// Try parsing as bare number
	if m := utteranceTagRe.FindStringSubmatch(tag); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			return id, true
		}
	}
	return 0, false
}
