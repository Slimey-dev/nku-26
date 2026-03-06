package summary

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"

	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
)

// utteranceRefRe matches [U123] references embedded in the markdown summary.
var utteranceRefRe = regexp.MustCompile(`\[U(\d+)\]`)

// PersistSummaryResults reads the markdown summary, extracts [U{id}] references,
// and persists everything to the summaries + summary_sources tables.
func PersistSummaryResults(
	ctx context.Context,
	queries *dbsqlc.Queries,
	workspacePath string,
	summaryFile string,
	briefingsFile string,
	sessionID int64,
	runID string,
	summaryType string,
) error {
	// Read markdown summary
	data, err := os.ReadFile(summaryFile)
	if err != nil {
		return fmt.Errorf("read summary file: %w", err)
	}
	markdown := string(data)

	// Get next version
	version, err := queries.GetNextSummaryVersion(ctx, dbsqlc.GetNextSummaryVersionParams{
		SessionID:   sessionID,
		SummaryType: summaryType,
		Language:    "cs",
	})
	if err != nil {
		return fmt.Errorf("get next version: %w", err)
	}

	// Read briefings JSON if available
	var contentJSON []byte
	if briefingsFile != "" {
		raw, err := os.ReadFile(briefingsFile)
		if err != nil {
			return fmt.Errorf("read briefings file: %w", err)
		}
		// Validate it's valid JSON before storing
		if !json.Valid(raw) {
			return fmt.Errorf("briefings file is not valid JSON")
		}
		contentJSON = raw
	}

	// Create summary record
	summaryID, err := queries.CreateSummary(ctx, dbsqlc.CreateSummaryParams{
		SessionID:          sessionID,
		SummaryType:        summaryType,
		Language:           "cs",
		Version:            version,
		ModelName:          "haiku-4.5+sonnet-4.6",
		PromptVersion:      "v2-map-reduce",
		ContentMarkdown:    markdown,
		ContentJson:        contentJSON,
		GeneratedFromRunID: runID,
	})
	if err != nil {
		return fmt.Errorf("create summary: %w", err)
	}

	// Extract [U{id}] references from markdown and create summary_sources
	matches := utteranceRefRe.FindAllStringSubmatch(markdown, -1)
	seen := map[int64]bool{}
	for _, m := range matches {
		utteranceID, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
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

	return nil
}
