# AGENTS.md (apps/jobs)

## Scope
Instructions for changes under `apps/jobs`.

## Stack
- Python + uv
- Libraries: pandas, polars, duckdb, pyarrow
- Containerized ephemeral job contract

## Job Contract
- Input mount path: `/work`
- Output mount path: `/out`
- Required output file: `/out/report.json`
- Optional artifacts: `/out/artifacts/*`

## Rules
- Keep `src/analysis.py` runnable in container and locally.
- Preserve CLI interface:
  - `python src/analysis.py --input <dir> --output <dir>`
- Do not break `/out/report.json` schema without coordinated API update.

## Commands
- Local run:
  - `cd apps/jobs && uv run python src/analysis.py --input ./contracts/sample-input --output ./contracts/sample-output`
- Tests (optional until test files exist):
  - `cd apps/jobs && uv run pytest -q || true`
