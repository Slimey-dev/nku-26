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

func NewWorkers(c client.Client, queries *dbsqlc.Queries, cfg config.Config) []worker.Worker {
	runner := jobs.Runner{Image: cfg.PythonJobsImage, WorkRoot: cfg.PythonJobsWorkRoot}
	summarizerRunner := jobs.Runner{Image: cfg.SummarizerImage, WorkRoot: cfg.SummaryWorkRoot}

	// Ingest worker
	w := worker.New(c, IngestTaskQueue, worker.Options{})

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
	w.RegisterActivityWithOptions(ingestActs.ScrapeSessionVotesDataset, activity.RegisterOptions{Name: ScrapeSessionVotesActivityName})
	w.RegisterActivityWithOptions(ingestActs.FinalizeIngest, activity.RegisterOptions{Name: FinalizeIngestActivityName})

	var aiClient *ai.Client
	if cfg.AnthropicAPIKey != "" {
		aiClient = ai.NewClient(cfg.AnthropicAPIKey)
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

	workers := []worker.Worker{w}

	// Summary worker on its own task queue
	if cfg.SummarizerImage != "" {
		sw := worker.New(c, SummaryTaskQueue, worker.Options{})
		summaryActs := &SummaryActivities{
			Queries:          queries,
			SummarizerRunner: summarizerRunner,
		}
		sw.RegisterWorkflow(SummaryWorkflow)
		sw.RegisterWorkflow(EnrichSummaryWorkflow)
		sw.RegisterActivityWithOptions(summaryActs.PrepareWorkspace, activity.RegisterOptions{Name: PrepareWorkspaceActivityName})
		sw.RegisterActivityWithOptions(summaryActs.RunSummarizer, activity.RegisterOptions{Name: RunSummarizerActivityName})
		sw.RegisterActivityWithOptions(summaryActs.PersistResults, activity.RegisterOptions{Name: PersistSummaryResultsActivityName})
		sw.RegisterActivityWithOptions(summaryActs.MarkSummaryRunCompleted, activity.RegisterOptions{Name: MarkSummaryRunCompletedActivityName})
		sw.RegisterActivityWithOptions(summaryActs.FetchSummaryForEnrich, activity.RegisterOptions{Name: FetchSummaryForEnrichActivityName})
		sw.RegisterActivityWithOptions(summaryActs.RunWebEnricher, activity.RegisterOptions{Name: RunWebEnricherActivityName})
		sw.RegisterActivityWithOptions(summaryActs.RunNkodEnricher, activity.RegisterOptions{Name: RunNkodEnricherActivityName})
		sw.RegisterActivityWithOptions(summaryActs.PersistEnrichResults, activity.RegisterOptions{Name: PersistEnrichResultsActivityName})
		workers = append(workers, sw)
	}

	return workers
}
