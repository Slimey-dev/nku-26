# Summarizer Agent Instructions

## Stack

- **Python 3.12+**, uv for package management
- **Anthropic Claude SDK** for agent-based summarization
- **Pydantic** for data validation

## Architecture

This service implements a file-based summarization pipeline using the Claude Agent SDK.
Claude is given tools to read files (`read_file`, `grep`, `list_files`, `word_count`) and
processes parliamentary session data exported as structured Markdown chunk files.

### Pipeline

1. **Chunk summarization** — Claude reads a single chunk file (~100K chars) and produces a summary with references
2. **Day merge** — Claude merges chunk summaries into a day summary, can access originals for verification
3. **Session merge** — Claude merges day summaries into a final session summary with executive overview

### File Structure

- `src/agent.py` — System prompts and Anthropic client setup
- `src/summarize.py` — Agent loop implementation with file tools, summarization tasks
- `src/cli.py` — CLI entrypoint (follows same pattern as `apps/jobs/`)

## Commands

```bash
# Local development
uv run python src/cli.py --input ./contracts/sample-input --output ./contracts/sample-output

# Docker
docker run --rm -v /work:/work -v /out:/out nku26-summarizer:local python src/cli.py --input /work --output /out
```

## Rules

- Keep CLI interface compatible: `python src/cli.py --input <dir> --output <dir>`
- Input is always `/work/input.json`, output always includes `/out/report.json`
- Don't change output schemas without coordinating with the Go API side
- System prompts are in Czech — the parliamentary data is Czech
