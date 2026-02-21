package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jakubdolezal/nku-26/gen"
	"github.com/jakubdolezal/nku-26/internal/config"
	dbsqlc "github.com/jakubdolezal/nku-26/internal/db/sqlc"
	"github.com/jakubdolezal/nku-26/internal/jobs"
	"github.com/nats-io/nats.go"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.temporal.io/sdk/client"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type DBQueries interface {
	CountJobs(ctx context.Context) (int64, error)
	CreateJob(ctx context.Context, arg dbsqlc.CreateJobParams) error
	UpdateJobResult(ctx context.Context, arg dbsqlc.UpdateJobResultParams) error
	GetJobByID(ctx context.Context, id string) (dbsqlc.GetJobByIDRow, error)
}

type Handler struct {
	cfg      config.Config
	db       Pinger
	queries  DBQueries
	js       nats.JetStreamContext
	temporal client.Client
	runner   jobs.Runner
}

func New(cfg config.Config, db Pinger, queries DBQueries, js nats.JetStreamContext, temporal client.Client) *Handler {
	return &Handler{
		cfg:      cfg,
		db:       db,
		queries:  queries,
		js:       js,
		temporal: temporal,
		runner: jobs.Runner{
			Image:    cfg.PythonJobsImage,
			WorkRoot: cfg.PythonJobsWorkRoot,
		},
	}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "http")
	})
	r.Mount("/", gen.HandlerFromMux(h, chi.NewRouter()))
	r.Get("/metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("# HELP app_up App health indicator\n"))
		_, _ = w.Write([]byte("# TYPE app_up gauge\n"))
		_, _ = w.Write([]byte("app_up 1\n"))
		_, _ = w.Write([]byte("# HELP app_jobs_total Number of jobs in table\n"))
		_, _ = w.Write([]byte("# TYPE app_jobs_total gauge\n"))
		count, err := h.queries.CountJobs(context.Background())
		if err != nil {
			count = 0
		}
		_, _ = w.Write([]byte("app_jobs_total " + strconv.FormatInt(count, 10) + "\n"))
	})
	return r
}

func (h *Handler) GetHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, gen.HealthResponse{Status: "ok"})
}

func (h *Handler) GetReadyz(w http.ResponseWriter, _ *http.Request) {
	checks := map[string]string{"db": "ok", "nats": "ok", "temporal": "ok"}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := h.db.Ping(ctx); err != nil {
		checks["db"] = err.Error()
	}
	if _, err := h.js.AccountInfo(); err != nil {
		checks["nats"] = err.Error()
	}
	if _, err := h.temporal.CheckHealth(ctx, nil); err != nil {
		checks["temporal"] = err.Error()
	}

	code := http.StatusOK
	status := "ready"
	for _, v := range checks {
		if v != "ok" {
			code = http.StatusServiceUnavailable
			status = "not_ready"
			break
		}
	}

	writeJSON(w, code, gen.ReadyResponse{Status: status, Checks: checks})
}

func (h *Handler) PostV1JobsAnalysis(w http.ResponseWriter, r *http.Request) {
	var req gen.CreateJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.SourceUrl == "" {
		http.Error(w, "source_url is required", http.StatusBadRequest)
		return
	}

	jobID := time.Now().UTC().Format("20060102150405.000000000")

	_ = h.queries.CreateJob(r.Context(), dbsqlc.CreateJobParams{
		ID:        jobID,
		SourceUrl: req.SourceUrl,
		ClaimHint: ptrOrNil(req.ClaimHint),
	})
	_, _ = h.js.Publish("jobs.analysis.requested", []byte(jobID))

	go func() {
		res, _ := h.runner.Run(context.Background(), jobID)
		_ = h.queries.UpdateJobResult(context.Background(), dbsqlc.UpdateJobResultParams{
			ID:         jobID,
			Status:     res.Status,
			ResultPath: ptrOrNil(res.ResultPath),
			Error:      ptrOrNil(res.Error),
		})
		subject := "jobs.analysis.completed"
		if res.Status != "completed" {
			subject = "jobs.analysis.failed"
		}
		_, _ = h.js.Publish(subject, []byte(jobID))
	}()

	writeJSON(w, http.StatusAccepted, gen.CreateJobResponse{JobId: jobID, Status: "queued"})
}

func (h *Handler) GetV1JobsJobId(w http.ResponseWriter, r *http.Request, jobID string) {
	job, err := h.queries.GetJobByID(r.Context(), jobID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	resp := gen.JobResponse{
		JobId:      job.ID,
		Status:     job.Status,
		ResultPath: derefOrEmpty(job.ResultPath),
		Error:      derefOrEmpty(job.Error),
	}
	writeJSON(w, http.StatusOK, resp)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func ptrOrNil(v string) *string {
	if v == "" {
		return nil
	}
	x := v
	return &x
}

func derefOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
