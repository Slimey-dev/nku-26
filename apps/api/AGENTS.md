# AGENTS.md (apps/api)

## Scope
Instructions for changes under `apps/api`.

## Stack
- Go + Chi
- OpenAPI-first (`openapi/openapi.yaml`) + `oapi-codegen`
- PostgreSQL with goose migrations in `../../migrations`
- SQL access via `sqlc` (`internal/db/sqlc`)
- NATS JetStream + Temporal placeholders

## Rules
- Do not add inline SQL in handlers/services.
- Add/update SQL only in `internal/db/queries/*.sql`.
- Regenerate sqlc after SQL changes.
- Keep OpenAPI as source of truth for HTTP contract.

## Commands (from repo root)
- `make api-generate`
- `make db-generate`
- `cd apps/api && go test ./...`

## Key Files
- Entrypoint: `cmd/api/main.go`
- Handlers: `internal/httpapi/handlers.go`
- DB wiring: `internal/db/db.go`
- SQL queries: `internal/db/queries/jobs.sql`
