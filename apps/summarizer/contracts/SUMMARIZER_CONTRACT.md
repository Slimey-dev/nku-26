# Summarizer Job Contract

## Overview

The summarizer service uses the Claude Agent SDK to produce hierarchical summaries of Czech parliamentary session data. Data is exported from PostgreSQL to structured Markdown files on disk. Claude reads, greps, and reasons over these files, producing summaries with traceable references.

## Job Types

### `summary_chunk`

Summarize a single chunk file.

**Input** (`/work/input.json`):

```json
{
  "job_type": "summary_chunk",
  "workspace": "/workspace",
  "chunk_file": "day_1/chunk_001.md",
  "output_dir": "/out"
}
```

**Output**:

- `/out/chunk_summary.json` — summary markdown + references array

### `summary_day_merge`

Merge chunk summaries into a day summary.

**Input** (`/work/input.json`):

```json
{
  "job_type": "summary_day_merge",
  "workspace": "/workspace",
  "day_dir": "day_1",
  "chunk_summaries": [
    "day_1/chunk_001_summary.json",
    "day_1/chunk_002_summary.json"
  ],
  "output_dir": "/out"
}
```

**Output**:

- `/out/day_summary.json` — merged day summary + references

### `summary_session_merge`

Merge day summaries into a session summary.

**Input** (`/work/input.json`):

```json
{
  "job_type": "summary_session_merge",
  "workspace": "/workspace",
  "day_summaries": ["day_1/day_summary.json", "day_2/day_summary.json"],
  "output_dir": "/out"
}
```

**Output**:

- `/out/session_summary.json` — final session summary + full reference chain

## Output Schema

All summary outputs share the same JSON schema:

```json
{
  "summary_markdown": "## Shrnutí jednacího dne ...\n\n...",
  "model": "claude-sonnet-4-20250514",
  "references": [
    {
      "section": "Topic or section heading",
      "claim": "Specific claim or fact from the summary",
      "sources": [
        {
          "file": "day_1/chunk_001.md",
          "utterance_tag": "U42",
          "line_start": 10,
          "line_end": 30
        }
      ]
    }
  ]
}
```

## Chunk File Format

Input chunk files use deterministic Markdown with YAML frontmatter:

```markdown
---
session: 9
term: 10
day: 1
day_date: "2026-01-15"
chunk: 1
chunk_total: 3
---

## Bod 1 – Kontrolní závěry NKÚ

### [U42] Jan Novák (ODS), 09:15

Full utterance text...

### [U43] Marie Svobodová (ANO), 09:22

Full utterance text...
```

Key conventions:

- `[U{id}]` tags in speaker headers are greppable utterance database IDs
- Agenda items are `##` headings
- Speakers are `###` headings with party and time
- Full text, never truncated
