package workflow

import (
	"context"
	"fmt"
	"time"

	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
	"github.com/jakubdolezal/nku-26/internal/ingest"
	"github.com/jakubdolezal/nku-26/internal/scraper"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	IngestTaskQueue            = "ingest-session-task-queue"
	IngestSessionWorkflowIDKey = "ingest-run-"

	DiscoverSessionActivityName = "discover-session"
	ScrapeDayActivityName       = "scrape-day"
	ScrapeVotesActivityName     = "scrape-votes"
	ScrapeMembersActivityName   = "scrape-members"
	FinalizeIngestActivityName  = "finalize-ingest"
)

// --- Workflow input ---

type IngestSessionWorkflowInput struct {
	RunID         string `json:"run_id"`
	TermNumber    int32  `json:"term_number"`
	SessionNumber int32  `json:"session_number"`
	SourceRootURL string `json:"source_root_url"`
}

// --- Activity inputs / outputs ---
// All outputs are small metadata only. Bulk data is persisted to the DB inside
// each activity so we never exceed Temporal's 4 MB payload limit.

type DiscoverSessionInput struct {
	RunID         string `json:"run_id"`
	SourceRootURL string `json:"source_root_url"`
	TermNumber    int32  `json:"term_number"`
	SessionNumber int32  `json:"session_number"`
}

type DiscoverSessionOutput struct {
	SessionURL    string                     `json:"session_url"`
	DayLinks      []scraper.DayLink          `json:"day_links"`
	AgendaItems   []ingest.DatasetAgendaItem `json:"agenda_items"`
	DayAgendaRefs []ingest.DatasetAgendaRef  `json:"day_agenda_refs"`
}

type ScrapeDayInput struct {
	RunID         string                     `json:"run_id"`
	DayURL        string                     `json:"day_url"`
	DayOrder      int32                      `json:"day_order"`
	TermNumber    int32                      `json:"term_number"`
	SessionNumber int32                      `json:"session_number"`
	SessionURL    string                     `json:"session_url"`
	AgendaItems   []ingest.DatasetAgendaItem `json:"agenda_items"`
	DayAgendaRefs []ingest.DatasetAgendaRef  `json:"day_agenda_refs"`
}

type ScrapeDayOutput struct {
	DayURL    string  `json:"day_url"`
	DayDate   *string `json:"day_date"`
	DayOrder  int32   `json:"day_order"`
	MemberIDs []int32 `json:"member_ids"`
}

type ScrapeVotesInput struct {
	RunID         string `json:"run_id"`
	SourceRootURL string `json:"source_root_url"`
	SessionURL    string `json:"session_url"`
	TermNumber    int32  `json:"term_number"`
	SessionNumber int32  `json:"session_number"`
}

type ScrapeVotesOutput struct {
	VoteCount int     `json:"vote_count"`
	MemberIDs []int32 `json:"member_ids"`
}

type ScrapeMembersInput struct {
	RunID         string  `json:"run_id"`
	SourceRootURL string  `json:"source_root_url"`
	TermNumber    int32   `json:"term_number"`
	PspIDs        []int32 `json:"psp_ids"`
}

type ScrapeMembersOutput struct {
	MemberCount int `json:"member_count"`
}

type FinalizeIngestInput struct {
	RunID         string `json:"run_id"`
	TermNumber    int32  `json:"term_number"`
	SessionNumber int32  `json:"session_number"`
	SessionURL    string `json:"session_url"`
}

// --- Workflow ---

func IngestSessionWorkflow(ctx workflow.Context, input IngestSessionWorkflowInput) error {
	logger := workflow.GetLogger(ctx)

	// 1. Discover session: scrape index page, persist term/session/agenda.
	discoverOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}
	var discoverOut DiscoverSessionOutput
	if err := workflow.ExecuteActivity(
		workflow.WithActivityOptions(ctx, discoverOpts),
		DiscoverSessionActivityName,
		DiscoverSessionInput{
			RunID:         input.RunID,
			SourceRootURL: input.SourceRootURL,
			TermNumber:    input.TermNumber,
			SessionNumber: input.SessionNumber,
		},
	).Get(ctx, &discoverOut); err != nil {
		return fmt.Errorf("discover session: %w", err)
	}
	logger.Info("session discovered",
		"days", len(discoverOut.DayLinks),
		"agenda_items", len(discoverOut.AgendaItems),
	)

	// 2. Scrape days in parallel + votes concurrently.
	dayOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}
	dayCtx := workflow.WithActivityOptions(ctx, dayOpts)

	// Launch all day activities as futures (parallel).
	dayFutures := make([]workflow.Future, len(discoverOut.DayLinks))
	for i, dl := range discoverOut.DayLinks {
		var dayRefs []ingest.DatasetAgendaRef
		for _, ref := range discoverOut.DayAgendaRefs {
			if ref.SourceURL == dl.URL {
				dayRefs = append(dayRefs, ref)
			}
		}
		dayFutures[i] = workflow.ExecuteActivity(dayCtx, ScrapeDayActivityName, ScrapeDayInput{
			RunID:         input.RunID,
			DayURL:        dl.URL,
			DayOrder:      dl.Order,
			TermNumber:    input.TermNumber,
			SessionNumber: input.SessionNumber,
			SessionURL:    discoverOut.SessionURL,
			AgendaItems:   discoverOut.AgendaItems,
			DayAgendaRefs: dayRefs,
		})
	}

	// 3. Launch votes in parallel with days (no dependency).
	voteOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 15 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}
	voteFuture := workflow.ExecuteActivity(
		workflow.WithActivityOptions(ctx, voteOpts),
		ScrapeVotesActivityName,
		ScrapeVotesInput{
			RunID:         input.RunID,
			SourceRootURL: input.SourceRootURL,
			SessionURL:    discoverOut.SessionURL,
			TermNumber:    input.TermNumber,
			SessionNumber: input.SessionNumber,
		},
	)

	// Collect day results.
	days := make([]ScrapeDayOutput, len(discoverOut.DayLinks))
	for i := range dayFutures {
		if err := dayFutures[i].Get(ctx, &days[i]); err != nil {
			return fmt.Errorf("scrape day %d (%s): %w", discoverOut.DayLinks[i].Order, discoverOut.DayLinks[i].URL, err)
		}
		logger.Info("day scraped", "day_order", days[i].DayOrder, "members_seen", len(days[i].MemberIDs))
	}

	// Collect vote results.
	var votesOut ScrapeVotesOutput
	if err := voteFuture.Get(ctx, &votesOut); err != nil {
		return fmt.Errorf("scrape votes: %w", err)
	}
	logger.Info("votes scraped", "votes", votesOut.VoteCount)

	// 4. Collect unique member IDs from days + votes.
	memberSet := map[int32]struct{}{}
	for _, d := range days {
		for _, id := range d.MemberIDs {
			memberSet[id] = struct{}{}
		}
	}
	for _, id := range votesOut.MemberIDs {
		memberSet[id] = struct{}{}
	}
	pspIDs := make([]int32, 0, len(memberSet))
	for id := range memberSet {
		pspIDs = append(pspIDs, id)
	}

	// 5. Scrape + persist member profiles.
	memberOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 15 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}
	var membersOut ScrapeMembersOutput
	if err := workflow.ExecuteActivity(
		workflow.WithActivityOptions(ctx, memberOpts),
		ScrapeMembersActivityName,
		ScrapeMembersInput{
			RunID:         input.RunID,
			SourceRootURL: input.SourceRootURL,
			TermNumber:    input.TermNumber,
			PspIDs:        pspIDs,
		},
	).Get(ctx, &membersOut); err != nil {
		return fmt.Errorf("scrape members: %w", err)
	}
	logger.Info("members scraped", "members", membersOut.MemberCount)

	// 6. Finalize: create summary stubs, mark run complete.
	finalizeOpts := workflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}
	if err := workflow.ExecuteActivity(
		workflow.WithActivityOptions(ctx, finalizeOpts),
		FinalizeIngestActivityName,
		FinalizeIngestInput{
			RunID:         input.RunID,
			TermNumber:    input.TermNumber,
			SessionNumber: input.SessionNumber,
			SessionURL:    discoverOut.SessionURL,
		},
	).Get(ctx, nil); err != nil {
		return fmt.Errorf("finalize ingest: %w", err)
	}
	logger.Info("ingest completed", "run_id", input.RunID)
	return nil
}

// --- Activity implementations ---

type IngestActivities struct {
	Queries  *dbsqlc.Queries
	Ingestor *ingest.Service
}

func (a *IngestActivities) DiscoverSession(ctx context.Context, input DiscoverSessionInput) (*DiscoverSessionOutput, error) {
	sc := scraper.New()
	result, err := scraper.DiscoverSession(sc, input.SourceRootURL, input.SessionNumber)
	if err != nil {
		return nil, err
	}

	agendaItems := make([]ingest.DatasetAgendaItem, len(result.AgendaItems))
	for i, ai := range result.AgendaItems {
		agendaItems[i] = ingest.DatasetAgendaItem{
			SourceAnchor: ai.SourceAnchor,
			SourceURL:    ai.SourceURL,
			AgendaNumber: ai.AgendaNumber,
			Title:        ai.Title,
			IsProcedural: ai.IsProcedural,
		}
	}
	dayRefs := make([]ingest.DatasetAgendaRef, len(result.DayAgendaRef))
	for i, ref := range result.DayAgendaRef {
		dayRefs[i] = ingest.DatasetAgendaRef{
			QAnchor:            ref.QAnchor,
			SourceURL:          ref.SourceURL,
			SequenceInDay:      ref.SequenceInDay,
			AgendaSourceAnchor: ref.AgendaSourceAnchor,
		}
	}

	term := ingest.DatasetTerm{
		TermNumber: input.TermNumber,
		Label:      fmt.Sprintf("PS %d", input.TermNumber),
	}
	session := ingest.DatasetSession{
		SessionNumber: input.SessionNumber,
		Status:        "known",
		SourceURL:     result.SessionURL,
	}
	if err := a.Ingestor.PersistSessionMeta(ctx, input.RunID, term, session, agendaItems); err != nil {
		return nil, err
	}
	if err := a.Ingestor.PersistPages(ctx, input.RunID, toDatasetPages(sc.Pages())); err != nil {
		activity.GetLogger(ctx).Warn("page persist failed", "error", err)
	}
	return &DiscoverSessionOutput{
		SessionURL:    result.SessionURL,
		DayLinks:      result.DayLinks,
		AgendaItems:   agendaItems,
		DayAgendaRefs: dayRefs,
	}, nil
}

func (a *IngestActivities) ScrapeDay(ctx context.Context, input ScrapeDayInput) (*ScrapeDayOutput, error) {
	sc := scraper.New()
	result, err := scraper.ScrapeDay(sc, input.DayURL, input.DayOrder)
	if err != nil {
		return nil, err
	}

	utterances := make([]ingest.DatasetUtterance, len(result.Utterances))
	for i, u := range result.Utterances {
		utterances[i] = ingest.DatasetUtterance{
			DayURL:             u.DayURL,
			AgendaSourceAnchor: u.AgendaSourceAnchor,
			MemberPspPersonID:  u.MemberPspPersonID,
			SpeakerLabelRaw:    u.SpeakerLabelRaw,
			SpeakerRoleRaw:     u.SpeakerRoleRaw,
			UtteranceSeq:       u.UtteranceSeq,
			TextRaw:            u.TextRaw,
			TextClean:          u.TextClean,
			SourceSpeechURL:    u.SourceSpeechURL,
			SourceAnchor:       u.SourceAnchor,
			AudioURL:           u.AudioURL,
			VideoRef:           u.VideoRef,
		}
	}
	chunks := make([]ingest.DatasetChunk, len(result.Chunks))
	for i, c := range result.Chunks {
		chunks[i] = ingest.DatasetChunk{
			DayURL:             c.DayURL,
			AgendaSourceAnchor: c.AgendaSourceAnchor,
			ChunkSeq:           c.ChunkSeq,
			TextRaw:            c.TextRaw,
			TextClean:          c.TextClean,
			SourceURL:          c.SourceURL,
		}
	}

	if err := a.Ingestor.PersistDayContent(ctx, input.RunID,
		input.TermNumber, input.SessionNumber, input.SessionURL,
		input.DayURL, result.DayDate, input.DayOrder,
		input.AgendaItems, input.DayAgendaRefs,
		utterances, chunks,
	); err != nil {
		return nil, err
	}
	if err := a.Ingestor.PersistPages(ctx, input.RunID, toDatasetPages(sc.Pages())); err != nil {
		activity.GetLogger(ctx).Warn("page persist failed", "error", err)
	}
	return &ScrapeDayOutput{
		DayURL:    result.DayURL,
		DayDate:   result.DayDate,
		DayOrder:  result.DayOrder,
		MemberIDs: result.MemberIDs,
	}, nil
}

func (a *IngestActivities) ScrapeVotes(ctx context.Context, input ScrapeVotesInput) (*ScrapeVotesOutput, error) {
	sc := scraper.New()
	result, err := scraper.ScrapeVotes(sc, input.SourceRootURL, input.TermNumber, input.SessionNumber)
	if err != nil {
		return nil, err
	}

	votes := make([]ingest.DatasetVote, len(result.Votes))
	for i, v := range result.Votes {
		votes[i] = ingest.DatasetVote{
			PspVoteIDG:          v.PspVoteIDG,
			VoteNumberInSession: v.VoteNumberInSession,
			AgendaSourceAnchor:  v.AgendaSourceAnchor,
			Title:               v.Title,
			VotedAt:             v.VotedAt,
			ResultLabel:         v.ResultLabel,
			ResultPassed:        v.ResultPassed,
			SourceVoteListURL:   v.SourceVoteListURL,
			SourceRollcallURL:   v.SourceRollcallURL,
		}
	}
	totals := make([]ingest.DatasetVoteTotals, len(result.VoteTotals))
	for i, t := range result.VoteTotals {
		totals[i] = ingest.DatasetVoteTotals{
			PspVoteIDG:     t.PspVoteIDG,
			PresentCount:   t.PresentCount,
			NeededCount:    t.NeededCount,
			YesCount:       t.YesCount,
			NoCount:        t.NoCount,
			AbstainCount:   t.AbstainCount,
			ExcusedCount:   t.ExcusedCount,
			NotLoggedCount: t.NotLoggedCount,
		}
	}
	ballots := make([]ingest.DatasetBallot, len(result.Ballots))
	for i, b := range result.Ballots {
		ballots[i] = ingest.DatasetBallot{
			PspVoteIDG:        b.PspVoteIDG,
			MemberPspPersonID: b.MemberPspPersonID,
			ClubNameAtVote:    b.ClubNameAtVote,
			BallotCode:        b.BallotCode,
			BallotLabel:       b.BallotLabel,
			SourceURL:         b.SourceURL,
		}
	}

	if err := a.Ingestor.PersistVotesWithStubs(ctx, input.RunID,
		input.TermNumber, input.SessionNumber, input.SessionURL,
		votes, totals, ballots,
	); err != nil {
		return nil, err
	}
	if err := a.Ingestor.PersistPages(ctx, input.RunID, toDatasetPages(sc.Pages())); err != nil {
		activity.GetLogger(ctx).Warn("page persist failed", "error", err)
	}
	return &ScrapeVotesOutput{
		VoteCount: len(result.Votes),
		MemberIDs: result.MemberIDs,
	}, nil
}

func (a *IngestActivities) ScrapeMembers(ctx context.Context, input ScrapeMembersInput) (*ScrapeMembersOutput, error) {
	sc := scraper.New()
	result, err := scraper.ScrapeMembers(sc, input.SourceRootURL, input.TermNumber, input.PspIDs)
	if err != nil {
		return nil, err
	}

	members := make([]ingest.DatasetMember, len(result.Members))
	for i, m := range result.Members {
		members[i] = ingest.DatasetMember{
			PspPersonID:     m.PspPersonID,
			FullName:        m.FullName,
			TitlesPrefix:    m.TitlesPrefix,
			TitlesSuffix:    m.TitlesSuffix,
			BirthDate:       m.BirthDate,
			ElectoralRegion: m.ElectoralRegion,
			CandidateParty:  m.CandidateParty,
			ProfileURL:      m.ProfileURL,
		}
	}
	affiliations := make([]ingest.DatasetAffiliation, len(result.Affiliations))
	for i, af := range result.Affiliations {
		affiliations[i] = ingest.DatasetAffiliation{
			MemberPspPersonID: af.MemberPspPersonID,
			AffiliationType:   af.AffiliationType,
			AffiliationName:   af.AffiliationName,
			ValidFrom:         af.ValidFrom,
			ValidTo:           af.ValidTo,
			SourceURL:         af.SourceURL,
		}
	}

	if err := a.Ingestor.PersistMembersAndAffiliations(ctx, input.RunID, members, affiliations); err != nil {
		return nil, err
	}
	if err := a.Ingestor.PersistPages(ctx, input.RunID, toDatasetPages(sc.Pages())); err != nil {
		activity.GetLogger(ctx).Warn("page persist failed", "error", err)
	}
	return &ScrapeMembersOutput{MemberCount: len(result.Members)}, nil
}

func (a *IngestActivities) FinalizeIngest(ctx context.Context, input FinalizeIngestInput) error {
	if err := a.Ingestor.FinalizeIngest(ctx, input.RunID, input.TermNumber, input.SessionNumber, input.SessionURL); err != nil {
		_ = markRunFailed(a.Queries, input.RunID, err.Error())
		return err
	}
	activity.GetLogger(ctx).Info("ingest finalized", "run_id", input.RunID)
	return nil
}

func markRunFailed(q *dbsqlc.Queries, runID string, msg string) error {
	return q.MarkIngestRunFailed(context.Background(), dbsqlc.MarkIngestRunFailedParams{
		ID:    runID,
		Error: &msg,
	})
}

func toDatasetPages(pages []scraper.PageMeta) []ingest.DatasetPage {
	out := make([]ingest.DatasetPage, len(pages))
	for i, p := range pages {
		out[i] = ingest.DatasetPage{
			URL:          p.URL,
			HTTPStatus:   p.HTTPStatus,
			ContentHash:  p.ContentHash,
			Encoding:     p.Encoding,
			ContentBytes: p.ContentBytes,
			ParseStatus:  p.ParseStatus,
			ParseError:   p.ParseError,
		}
	}
	return out
}
