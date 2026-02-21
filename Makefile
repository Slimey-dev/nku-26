.PHONY: up down logs api-generate db-generate migrate-up migrate-down migrate-create test dev-api dev-web dev-jobs

up:
	docker compose up --build -d

down:
	docker compose down -v

logs:
	docker compose logs -f --tail=200

api-generate:
	cd apps/api && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.5.0 -config oapi-codegen.yaml openapi/openapi.yaml

db-generate:
	docker run --rm -v "$$PWD:/src" -w /src/apps/api sqlc/sqlc:1.27.0 generate

migrate-up:
	goose -dir migrations postgres "postgres://$${POSTGRES_USER:-postgres}:$${POSTGRES_PASSWORD:-postgres}@localhost:$${POSTGRES_PORT:-5432}/$${POSTGRES_DB:-nku26}?sslmode=disable" up

migrate-down:
	goose -dir migrations postgres "postgres://$${POSTGRES_USER:-postgres}:$${POSTGRES_PASSWORD:-postgres}@localhost:$${POSTGRES_PORT:-5432}/$${POSTGRES_DB:-nku26}?sslmode=disable" down

migrate-create:
	@if [ -z "$(name)" ]; then echo "usage: make migrate-create name=add_table"; exit 1; fi
	goose -dir migrations create $(name) sql

test:
	cd apps/api && go test ./...
	cd apps/jobs && uv run pytest -q || true
	cd apps/web && pnpm test -- --runInBand || true

dev-api:
	cd apps/api && go run ./cmd/api

dev-web:
	cd apps/web && pnpm dev --host

dev-jobs:
	cd apps/jobs && uv run python src/analysis.py --input ./contracts/sample-input --output ./contracts/sample-output
