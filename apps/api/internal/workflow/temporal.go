package workflow

import (
	"github.com/jakubdolezal/nku-26/internal/ai"
	"github.com/jakubdolezal/nku-26/internal/config"
	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
	"github.com/jakubdolezal/nku-26/internal/hlidac"
	"github.com/jakubdolezal/nku-26/internal/ingest"
	"github.com/jakubdolezal/nku-26/internal/jobs"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

func NewClient(cfg config.Config) (client.Client, error) {
	return client.Dial(client.Options{
		HostPort:  cfg.TemporalAddress,
		Namespace: cfg.TemporalNamespace,
	})
}

func NewWorker(c client.Client, queries *dbsqlc.Queries, cfg config.Config) worker.Worker {
	w := worker.New(c, IngestTaskQueue, worker.Options{})
	runner := jobs.Runner{Image: cfg.PythonJobsImage, WorkRoot: cfg.PythonJobsWorkRoot}
	summarizerRunner := jobs.Runner{Image: cfg.SummarizerImage, WorkRoot: cfg.SummaryWorkRoot}

	// Ingest activities (Hlídač státu API)
	var hlidacClient *hlidac.Client
	if cfg.HlidacAPIKey != "" {
		hlidacClient = hlidac.NewClient(cfg.HlidacAPIURL, cfg.HlidacAPIKey)
	}
	ingestActs := &IngestActivities{
		Queries:  queries,
		Ingestor: ingest.NewService(queries),
		Hlidac:   hlidacClient,
		Runner:   runner,
	}
	w.RegisterWorkflow(IngestSessionWorkflow)
	w.RegisterWorkflow(MemberScrapeWorkflow)
	w.RegisterActivityWithOptions(ingestActs.ScrapeSessionDataset, activity.RegisterOptions{Name: ScrapeSessionActivityName})
	w.RegisterActivityWithOptions(ingestActs.ScrapeMembersDataset, activity.RegisterOptions{Name: ScrapeMembersActivityName})
	w.RegisterActivityWithOptions(ingestActs.DiscoverSession, activity.RegisterOptions{Name: DiscoverSessionActivityName})
	w.RegisterActivityWithOptions(ingestActs.FetchSpeechBatch, activity.RegisterOptions{Name: FetchSpeechBatchActivityName})
	w.RegisterActivityWithOptions(ingestActs.FinalizeIngest, activity.RegisterOptions{Name: FinalizeIngestActivityName})

	var aiClient *ai.Client
	if cfg.AnthropicAPIKey != "" {
		aiClient = ai.NewClient(cfg.AnthropicAPIKey)
	}

	// Summary workflow (Claude Agent SDK, file-based chunked pipeline)
	if cfg.SummarizerImage != "" {
		summaryActs := &SummaryActivities{
			Queries:          queries,
			SummarizerRunner: summarizerRunner,
		}
		w.RegisterWorkflow(SummaryWorkflow)
		w.RegisterActivityWithOptions(summaryActs.PrepareWorkspace, activity.RegisterOptions{Name: PrepareWorkspaceActivityName})
		w.RegisterActivityWithOptions(summaryActs.SummarizeChunk, activity.RegisterOptions{Name: SummarizeChunkActivityName})
		w.RegisterActivityWithOptions(summaryActs.MergeDaySummary, activity.RegisterOptions{Name: MergeDaySummaryActivityName})
		w.RegisterActivityWithOptions(summaryActs.MergeSessionSummary, activity.RegisterOptions{Name: MergeSessionSummaryActivityName})
		w.RegisterActivityWithOptions(summaryActs.PersistResults, activity.RegisterOptions{Name: PersistSummaryResultsActivityName})
		w.RegisterActivityWithOptions(summaryActs.MarkSummaryRunCompleted, activity.RegisterOptions{Name: MarkSummaryRunCompletedActivityName})
	}

	if aiClient != nil {
		factCheckActs := &FactCheckActivities{
			Queries: queries,
			AI:      aiClient,
			Runner:  runner,
		}
		w.RegisterWorkflow(FactCheckWorkflow)
		w.RegisterActivityWithOptions(factCheckActs.RunFactCheck, activity.RegisterOptions{Name: RunFactCheckActivityName})
	}

	return w
}
