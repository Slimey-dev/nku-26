# nku-26 (Hackathon Scaffold)

Lean monorepo scaffold with:
- Go API (`chi`, OpenAPI via `oapi-codegen`, `sqlc`)
- PostgreSQL + `goose` migrations
- NATS JetStream
- Temporal + Temporal UI
- OpenTelemetry + Prometheus + Grafana
- Python ephemeral jobs (`uv`, pandas/polars/duckdb/pyarrow)
- React web (`Vite`, TypeScript, TanStack Query + Router, Tailwind)

## Repository Layout

- `apps/api` - Go API service
- `apps/jobs` - Python job container and local contract test input/output
- `apps/web` - Vite + React frontend
- `migrations` - SQL migrations managed by `goose`
- `infra/observability` - OTEL Collector, Prometheus, Grafana provisioning
- `infra/temporal` - Temporal-related docs/config helpers

## Prerequisites

- Docker + Docker Compose
- Go `1.23+` (for local API dev)
- `goose` CLI (for local migration commands)
- Node.js + `pnpm` (for local web dev/tests)
- `uv` (for local Python jobs/tests)

## Quick Start (Docker)

1. Copy env file:
   - `cp .env.example .env`
2. Start the stack:
   - `make up`
3. Verify services:
   - API health: `http://localhost:8080/healthz`
   - API readiness: `http://localhost:8080/readyz`
   - API metrics: `http://localhost:8080/metrics`
   - Web: `http://localhost:5173`
   - Grafana: `http://localhost:3000` (`admin` / `admin`)
   - Prometheus: `http://localhost:9090`
   - Temporal UI: `http://localhost:8233`
   - NATS monitoring: `http://localhost:8222`

## Common Commands

Use either `make` or `task` (both expose the same workflows).

- `make up|down|logs`
- `make api-generate`
- `make db-generate`
- `make migrate-up|migrate-down|migrate-create name=add_table`
- `make test`
- `make dev-api|dev-web|dev-jobs`

## API Endpoints

- `GET /healthz`
- `GET /readyz`
- `POST /v1/jobs/analysis`
- `GET /v1/jobs/{jobId}`
- `POST /v1/ingest/sessions/{sessionNumber}`
- `GET /v1/ingest/runs/{ingestRunId}`
- `GET /v1/sessions/{sessionNumber}/summary?type=session|day|agenda|speaker|vote_overview&version=<n>`

OpenAPI source: `apps/api/openapi/openapi.yaml`

## Jobs Contract

Python jobs run as ephemeral containers with:
- input mounted at `/work`
- output written to `/out/report.json`

Local run example:
- `cd apps/jobs && uv run python src/analysis.py --input ./contracts/sample-input --output ./contracts/sample-output`

## Notes

- This is intentionally hackathon-scoped (no auth/hardening yet).
- `make db-generate` runs `sqlc` in Docker (no local `sqlc` install required).
- `make migrate-*` commands require a local `goose` binary.
