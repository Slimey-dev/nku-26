# nku-26

Full-stack application for scraping, analyzing and visualizing Czech parliamentary session data from [PSP.cz](https://www.psp.cz). Ingests stenographic records, votes, and member profiles, then generates AI-powered summaries and fact-checks using Claude.

## Architecture

```
┌────────────┐     ┌──────────┐     ┌───────────┐
│  React Web │────▶│  Go API  │────▶│ PostgreSQL│
│  (Vite)    │     │  (Chi)   │     │           │
└────────────┘     └────┬─────┘     └───────────┘
                        │
                   ┌────▼─────┐     ┌───────────┐
                   │ Temporal  │────▶│  Python   │
                   │ Workflows │    │  Jobs     │
                   └──────────┘     └───────────┘
```

| Service       | Port | Purpose                                      |
| ------------- | ---- | -------------------------------------------- |
| `api`         | 8080 | Go HTTP API (OpenAPI-first, Chi router)      |
| `web`         | 5173 | React frontend (Vite + TanStack)             |
| `postgres`    | 5432 | Primary data store                           |
| `temporal`    | 7233 | Workflow orchestration engine                |
| `temporal-ui` | 8233 | Temporal dashboard                           |
| `jobs-base`   | —    | Python container for ephemeral analysis jobs |

## Repository Layout

```
apps/
  api/          Go API service (Chi, oapi-codegen, sqlc, Temporal SDK)
  jobs/         Python analysis container (uv, pandas, polars, duckdb)
  web/          Vite + React frontend (TypeScript, TanStack, Tailwind)
migrations/     SQL migrations (goose)
infra/          Temporal config helpers
```

## Prerequisites

- Docker + Docker Compose
- Go 1.23+ (local API dev)
- `goose` CLI (local migration commands)
- Node.js + `pnpm` (local web dev)
- `uv` (local Python jobs/tests)

## Quick Start

```bash
cp .env.example .env
make up
```

Verify:

- API health: http://localhost:8080/healthz
- Web UI: http://localhost:5173
- Temporal UI: http://localhost:8233

## Commands

Use `make` or `task` (both expose the same workflows).

| Command                                 | Purpose                                      |
| --------------------------------------- | -------------------------------------------- |
| `make up` / `make down` / `make logs`   | Manage Docker Compose stack                  |
| `make api-generate`                     | Regenerate Go server from OpenAPI spec       |
| `make db-generate`                      | Regenerate Go models from SQL queries (sqlc) |
| `make migrate-up` / `migrate-down`      | Apply / rollback migrations                  |
| `make migrate-create name=add_table`    | Create new migration skeleton                |
| `make test`                             | Run Go + Python + React tests                |
| `make dev-api` / `dev-web` / `dev-jobs` | Local dev servers                            |

## API Endpoints

OpenAPI source: `apps/api/openapi/openapi.yaml`

### Health

- `GET /healthz` — basic health check
- `GET /readyz` — readiness (DB + Temporal)

### Sessions

- `GET /v1/sessions` — list sessions (paginated)
- `GET /v1/sessions/{sessionNumber}/days` — session days
- `GET /v1/sessions/{sessionNumber}/summary` — AI-generated summaries (`type`: session, day, agenda, speaker, vote_overview)
- `GET /v1/sessions/{sessionNumber}/votes` — votes in session
- `GET /v1/sessions/{sessionNumber}/fact-checks` — fact-checks for session

### Votes

- `GET /v1/votes/{voteId}` — vote detail with party breakdown and individual ballots

### Members

- `GET /v1/members` — list parliament members (filterable by party, paginated)
- `GET /v1/members/{memberId}` — member profile + affiliations

### Ingest

- `POST /v1/ingest/sessions/{sessionNumber}` — trigger scraping of a session from PSP.cz (returns `202`)
- `GET /v1/ingest/runs/{ingestRunId}` — poll ingest run status

### Fact-Check

- `POST /v1/fact-check` — trigger AI fact-checking of a parliamentary claim (returns `202`)

## Temporal Workflows

### Ingest Workflow

Scrapes a parliamentary session from PSP.cz: discovers agenda items and day links, fetches speeches in parallel (cp1250 decoding, 8 concurrent fetches with retry), scrapes votes and member profiles, then finalizes the run.

### Summary Workflow

Passes session utterances to Claude to generate structured summaries. Supports multiple summary types (session, day, agenda, speaker, vote overview) with versioning.

### Fact-Check Workflow

Extracts claims from text via Claude, gathers evidence using ephemeral Python containers, then has Claude produce a verdict (`true`, `false`, `misleading`, `unverifiable`) with sourced explanations.

## Python Jobs

Ephemeral containers with input at `/work` and output at `/out/report.json`.

```bash
# Local run
cd apps/jobs
uv run python src/analysis.py --input ./contracts/sample-input --output ./contracts/sample-output
```

See `apps/jobs/contracts/JOB_CONTRACT.md` for the full I/O contract.

## Notes

- Hackathon-scoped — no auth/hardening.
- `make db-generate` runs sqlc in Docker (no local install required).
- `make migrate-*` requires a local `goose` binary.
- Default parliament term is hardcoded to **10** (2025 session).
