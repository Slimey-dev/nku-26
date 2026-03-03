package workflow

import (
	"github.com/jakubdolezal/nku-26/internal/ai"
	"github.com/jakubdolezal/nku-26/internal/config"
	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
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

	// Ingest activities (native Go scraper, no Docker)
	ingestActs := &IngestActivities{
		Queries:  queries,
		Ingestor: ingest.NewService(queries),
	}
	w.RegisterWorkflow(IngestSessionWorkflow)
	w.RegisterActivityWithOptions(ingestActs.DiscoverSession, activity.RegisterOptions{Name: DiscoverSessionActivityName})
	w.RegisterActivityWithOptions(ingestActs.ScrapeDay, activity.RegisterOptions{Name: ScrapeDayActivityName})
	w.RegisterActivityWithOptions(ingestActs.ScrapeVotes, activity.RegisterOptions{Name: ScrapeVotesActivityName})
	w.RegisterActivityWithOptions(ingestActs.ScrapeMembers, activity.RegisterOptions{Name: ScrapeMembersActivityName})
	w.RegisterActivityWithOptions(ingestActs.FinalizeIngest, activity.RegisterOptions{Name: FinalizeIngestActivityName})

	runner := jobs.Runner{Image: cfg.PythonJobsImage, WorkRoot: cfg.PythonJobsWorkRoot}

	var aiClient *ai.Client
	if cfg.AnthropicAPIKey != "" {
		aiClient = ai.NewClient(cfg.AnthropicAPIKey)
	}

	if aiClient != nil {
		summaryActs := &SummaryActivities{
			Queries: queries,
			AI:      aiClient,
		}
		w.RegisterWorkflow(SummaryWorkflow)
		w.RegisterActivityWithOptions(summaryActs.RunSummary, activity.RegisterOptions{Name: RunSummaryActivityName})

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
