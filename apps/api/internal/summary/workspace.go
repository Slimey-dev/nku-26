package summary

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
)

// MaxChunkChars is the target chunk size in characters (~30K).
const MaxChunkChars = 30_000

// WorkspaceResult is returned by PrepareWorkspace to the workflow.
type WorkspaceResult struct {
	WorkspacePath string      `json:"workspace_path"`
	Chunks        []ChunkInfo `json:"chunks"`
	SessionID     int64       `json:"session_id"`
}

// ChunkInfo describes a single chunk file.
type ChunkInfo struct {
	File     string `json:"file"`
	DayOrder int    `json:"day_order"`
}

// ManifestEntry maps a line in a chunk file to a DB record.
type ManifestEntry struct {
	Line         int    `json:"line"`
	Type         string `json:"type"`
	ID           int64  `json:"id"`
	MemberID     *int64 `json:"member_id,omitempty"`
	AgendaItemID *int64 `json:"agenda_item_id,omitempty"`
}

// ManifestFile describes one chunk file's entries in the manifest.
type ManifestFile struct {
	DayID   int64           `json:"day_id"`
	Entries []ManifestEntry `json:"entries"`
}

// Manifest is the root manifest mapping files to DB records.
type Manifest struct {
	SessionID     int64                   `json:"session_id"`
	TermNumber    int                     `json:"term_number"`
	SessionNumber int                     `json:"session_number"`
	Files         map[string]ManifestFile `json:"files"`
}

type dayGroup struct {
	dayOrder int
	dayDate  string
	dayID    int64
	rows     []dbsqlc.GetAllUtterancesForSessionRow
}

// PrepareWorkspace exports session data from DB to structured Markdown files.
// If maxChunks > 0, only that many chunks are written (for test mode).
func PrepareWorkspace(
	ctx context.Context,
	queries *dbsqlc.Queries,
	workRoot string,
	workflowID string,
	termNumber int,
	sessionNumber int,
	maxChunks int,
) (*WorkspaceResult, error) {
	wsPath := filepath.Join(workRoot, workflowID)

	session, err := queries.GetSessionByTermAndNumber(ctx, dbsqlc.GetSessionByTermAndNumberParams{
		TermNumber:    int32(termNumber),
		SessionNumber: int32(sessionNumber),
	})
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}

	utterances, err := queries.GetAllUtterancesForSession(ctx, dbsqlc.GetAllUtterancesForSessionParams{
		TermNumber:    int32(termNumber),
		SessionNumber: int32(sessionNumber),
	})
	if err != nil {
		return nil, fmt.Errorf("get utterances: %w", err)
	}
	if len(utterances) == 0 {
		return nil, fmt.Errorf("no utterances found for term %d session %d", termNumber, sessionNumber)
	}

	dayMap := map[int32]*dayGroup{}
	var dayOrders []int32
	for _, u := range utterances {
		if _, ok := dayMap[u.DayOrder]; !ok {
			dg := &dayGroup{
				dayOrder: int(u.DayOrder),
				dayID:    u.SessionDayID,
			}
			if u.DayDate.Valid {
				dg.dayDate = u.DayDate.Time.Format("2006-01-02")
			}
			dayMap[u.DayOrder] = dg
			dayOrders = append(dayOrders, u.DayOrder)
		}
		dayMap[u.DayOrder].rows = append(dayMap[u.DayOrder].rows, u)
	}

	manifest := Manifest{
		SessionID:     session.ID,
		TermNumber:    termNumber,
		SessionNumber: sessionNumber,
		Files:         make(map[string]ManifestFile),
	}
	var allChunks []ChunkInfo

	for _, dayOrd := range dayOrders {
		dg := dayMap[dayOrd]
		chunks, err := writeDay(wsPath, termNumber, sessionNumber, dg.dayOrder, dg.dayDate, dg.rows, &manifest)
		if err != nil {
			return nil, fmt.Errorf("write day %d: %w", dg.dayOrder, err)
		}
		allChunks = append(allChunks, chunks...)
		if maxChunks > 0 && len(allChunks) >= maxChunks {
			allChunks = allChunks[:maxChunks]
			break
		}
	}

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal manifest: %w", err)
	}
	if err := os.WriteFile(filepath.Join(wsPath, "manifest.json"), manifestBytes, 0o644); err != nil {
		return nil, fmt.Errorf("write manifest: %w", err)
	}

	return &WorkspaceResult{
		WorkspacePath: wsPath,
		Chunks:        allChunks,
		SessionID:     session.ID,
	}, nil
}

// OverlapUtterances is the number of utterances from the end of one chunk
// that are repeated at the start of the next chunk for context continuity.
const OverlapUtterances = 3

type chunkData struct {
	sb      strings.Builder
	entries []ManifestEntry
	line    int
}

// renderUtterance appends a single utterance to a chunkData and returns the ManifestEntry.
func renderUtterance(ch *chunkData, u dbsqlc.GetAllUtterancesForSessionRow, showAgenda bool) ManifestEntry {
	if showAgenda && u.AgendaTitle != nil {
		agendaNum := ""
		if u.AgendaNumber != nil {
			agendaNum = fmt.Sprintf("Bod %d – ", *u.AgendaNumber)
		}
		ch.sb.WriteString(fmt.Sprintf("\n## %s%s\n\n", agendaNum, *u.AgendaTitle))
		ch.line += 3
	}

	speaker := "Neznámý řečník"
	if u.MemberName != "" {
		speaker = u.MemberName
	} else if u.SpeakerLabelRaw != "" {
		speaker = u.SpeakerLabelRaw
	}
	party := ""
	if u.MemberParty != nil {
		party = fmt.Sprintf(" (%s)", *u.MemberParty)
	}
	timeStr := ""
	if u.StartedAt.Valid {
		timeStr = fmt.Sprintf(", %s", u.StartedAt.Time.Format("15:04"))
	}

	headerLine := ch.line + 1
	ch.sb.WriteString(fmt.Sprintf("### [U%d] %s%s%s\n", u.ID, speaker, party, timeStr))
	ch.line++
	ch.sb.WriteString(u.TextClean)
	ch.sb.WriteString("\n\n")
	ch.line += strings.Count(u.TextClean, "\n") + 2

	entry := ManifestEntry{
		Line:         headerLine,
		Type:         "utterance",
		ID:           u.ID,
		AgendaItemID: u.AgendaItemID,
	}
	if u.MemberID != nil {
		entry.MemberID = u.MemberID
	}
	return entry
}

func writeDay(
	wsPath string,
	term, session, dayOrder int,
	dayDate string,
	rows []dbsqlc.GetAllUtterancesForSessionRow,
	manifest *Manifest,
) ([]ChunkInfo, error) {
	dayDir := fmt.Sprintf("day_%d", dayOrder)
	dirPath := filepath.Join(wsPath, dayDir)
	if err := os.MkdirAll(dirPath, 0o755); err != nil {
		return nil, err
	}

	// Phase 1: determine split points (row indices where each chunk starts)
	splitPoints := []int{0}
	charCount := 0
	currentAgenda := int64(-1)
	for i, u := range rows {
		agendaID := int64(0)
		if u.AgendaItemID != nil {
			agendaID = *u.AgendaItemID
		}
		uLen := len(u.TextClean) + 80 // approximate header overhead
		softOver := charCount > MaxChunkChars && agendaID != currentAgenda
		hardOver := charCount > 2*MaxChunkChars
		if (softOver || hardOver) && charCount > 0 {
			splitPoints = append(splitPoints, i)
			charCount = 0
		}
		currentAgenda = agendaID
		charCount += uLen
	}

	// Phase 2: render each chunk with overlap
	totalChunks := len(splitPoints)
	var chunkInfos []ChunkInfo

	for ci := 0; ci < totalChunks; ci++ {
		startIdx := splitPoints[ci]
		endIdx := len(rows)
		if ci+1 < totalChunks {
			endIdx = splitPoints[ci+1]
		}

		ch := &chunkData{line: 0}

		// Add overlap from previous chunk (last N utterances before startIdx)
		overlapStart := startIdx - OverlapUtterances
		if ci > 0 && overlapStart < splitPoints[ci-1] {
			overlapStart = splitPoints[ci-1]
		}
		if ci > 0 && overlapStart < startIdx {
			ch.sb.WriteString("<!-- overlap start -->\n")
			ch.line++
			for j := overlapStart; j < startIdx; j++ {
				showAgenda := j == overlapStart || (rows[j].AgendaTitle != nil)
				renderUtterance(ch, rows[j], showAgenda)
			}
			ch.sb.WriteString("<!-- overlap end -->\n\n")
			ch.line += 2
			// Don't add overlap entries to manifest (they belong to the previous chunk)
		}

		// Render the main content
		for j := startIdx; j < endIdx; j++ {
			showAgenda := rows[j].AgendaTitle != nil
			entry := renderUtterance(ch, rows[j], showAgenda)
			ch.entries = append(ch.entries, entry)
		}

		// Write chunk file
		chunkNum := ci + 1
		fileName := fmt.Sprintf("chunk_%03d.md", chunkNum)
		relPath := filepath.Join(dayDir, fileName)

		var fb strings.Builder
		fb.WriteString("---\n")
		fb.WriteString(fmt.Sprintf("session: %d\n", session))
		fb.WriteString(fmt.Sprintf("term: %d\n", term))
		fb.WriteString(fmt.Sprintf("day: %d\n", dayOrder))
		if dayDate != "" {
			fb.WriteString(fmt.Sprintf("day_date: \"%s\"\n", dayDate))
		}
		fb.WriteString(fmt.Sprintf("chunk: %d\n", chunkNum))
		fb.WriteString(fmt.Sprintf("chunk_total: %d\n", totalChunks))
		fb.WriteString("---\n\n")

		frontmatter := fb.String()
		frontmatterLines := strings.Count(frontmatter, "\n")

		for j := range ch.entries {
			ch.entries[j].Line += frontmatterLines
		}

		fullContent := frontmatter + ch.sb.String()
		filePath := filepath.Join(wsPath, relPath)
		if err := os.WriteFile(filePath, []byte(fullContent), 0o644); err != nil {
			return nil, fmt.Errorf("write %s: %w", relPath, err)
		}

		dayID := int64(0)
		if len(rows) > 0 {
			dayID = rows[0].SessionDayID
		}

		manifest.Files[relPath] = ManifestFile{
			DayID:   dayID,
			Entries: ch.entries,
		}

		chunkInfos = append(chunkInfos, ChunkInfo{
			File:     relPath,
			DayOrder: dayOrder,
		})
	}

	return chunkInfos, nil
}
