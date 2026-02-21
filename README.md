# nku-26 (Hackathon Scaffold)

Lean monorepo scaffold for:
- Go API (`chi`, OpenAPI + `oapi-codegen`)
- Typed SQL access via `sqlc`
- PostgreSQL + `goose` migrations
- NATS JetStream
- Temporal
- OpenTelemetry + Prometheus + Grafana (minimal)
- Python ephemeral jobs (`uv`, pandas/polars, duckdb, pyarrow)
- React web (`Vite`, TS, TanStack Query + Router, Tailwind + shadcn-style primitives)

## Quick start

1. Copy env file:
   - `cp .env.example .env`
2. Start stack:
   - `make up`
3. Open:
   - API: `http://localhost:8080/healthz`
   - Web: `http://localhost:5173`
   - Grafana: `http://localhost:3000` (`admin` / `admin`)
   - Prometheus: `http://localhost:9090`
   - Temporal UI: `http://localhost:8233`

## Commands

- `make up|down|logs`
- `make api-generate`
- `make db-generate`
- `make migrate-up|migrate-down|migrate-create name=...`
- `make test`
- `make dev-api|dev-web|dev-jobs`

## Notes

- Hackathon scope only: no auth, no advanced monitoring, no hardening.
- Python jobs use `/work` and must write `/out/report.json`.
- DB workflow: edit SQL in `apps/api/internal/db/queries`, run `make db-generate`, then build/test.
