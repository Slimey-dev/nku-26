# Summarizer NKOD Implementation Plan

## Goal

Implement the smallest useful NKOD follow-up step on top of the current summarizer pipeline.

Scope for the hackathon version:

- keep the current web enrichment flow unchanged
- add one new NKOD enrichment step after web enrichment
- use the base synthesized summary for NKOD claim and dataset discovery
- inject NKOD context into the already web-enriched summary
- write NKOD references to a separate artifact such as `nkod_sources.json`

Non-goals for this implementation:

- no refactor of the existing web enrichment architecture
- no unified evidence schema across web and NKOD
- no broad API redesign
- no RDF-native dataset extraction beyond trivial text handling

## Current Baseline

The current summarizer flow is:

1. `apps/summarizer/src/summarize.py`: Haiku chunk extraction
2. `apps/summarizer/src/summarize.py`: Sonnet synthesis
3. `apps/summarizer/src/enrich.py`: web enrichment
4. `apps/summarizer/src/cli.py`: writes `summary.md`, `briefings.json`, `web_sources.json`

The easiest insertion point is after `run_enrichment(...)` returns in `apps/summarizer/src/summarize.py`.

## Target End State

After implementation, the pipeline should be:

1. extract briefings
2. synthesize base summary
3. run existing web enrichment unchanged
4. run new NKOD enrichment using the base summary plus the web-enriched summary
5. write:
   - `summary.md`
   - `briefings.json`
   - `web_sources.json`
   - `nkod_sources.json`

The returned dict from `run_summarizer_agent(...)` should include `nkod_sources` in addition to the existing fields.

## Implementation Strategy

Build this in four thin slices:

1. NKOD orchestration scaffolding
2. NKOD dataset discovery
3. NKOD fetch and evidence extraction
4. NKOD summary injection and output wiring

Each slice should leave the existing web path working.

## File-Level Plan

### `apps/summarizer/src/summarize.py`

Changes:

- keep `summary_md` as the base synthesized summary
- keep `enriched_md, web_sources = run_enrichment(client, summary_md)` exactly as the current web pass
- add a new call after the web pass:
  - `final_md, nkod_sources = run_nkod_enrichment(client, base_summary_md=summary_md, web_enriched_md=enriched_md, workspace=workspace)`
- write `final_md` to `summary.md`
- return `nkod_sources` in the result dict
- update logs and docstring from 3-pass to 4-pass

Concrete result shape:

```python
return {
    "summary": final_md,
    "briefings": briefings_data,
    "web_sources": web_sources,
    "nkod_sources": nkod_sources,
}
```

### `apps/summarizer/src/cli.py`

Changes:

- for `summarize_session`, keep current outputs
- add writing of `nkod_sources.json`
- update model label to mention NKOD only if the step is enabled and returns results; for hackathon simplicity it is acceptable to always use one model label like `haiku-4.5+sonnet-4.6+web+nkod` only after the feature ships
- for `enrich_summary`, decide whether to keep it web-only or add a new `enrich_summary_with_nkod` behavior

Recommended hackathon choice:

- keep `enrich_summary` unchanged for now
- only wire NKOD into `summarize_session`

Reason:

- avoids touching an extra entrypoint unless needed

### `apps/summarizer/src/enrich.py`

Changes:

- keep all existing web-enrichment functions intact
- append a new NKOD section to the file rather than mixing logic into current functions
- add new prompts and helper functions for Pass 4

Recommended new functions:

- `identify_nkod_topics(client, base_summary_md: str) -> list[dict]`
- `collect_nkod_candidates(base_summary_md: str, claim_tasks: list[dict]) -> list[dict]`
- `select_nkod_datasets(client, base_summary_md: str, claim_tasks: list[dict], candidates: list[dict]) -> list[dict]`
- `collect_nkod_evidence(client, workspace: str, selections: list[dict]) -> list[dict]`
- `inject_nkod_context(client, web_enriched_md: str, nkod_evidence: list[dict]) -> str`
- `run_nkod_enrichment(client, base_summary_md: str, web_enriched_md: str, workspace: str) -> tuple[str, list[dict]]`

Important constraint:

- do not change `run_enrichment(...)` signature or internal behavior unless absolutely necessary

### `apps/summarizer/src/agent.py`

Changes:

- leave current extraction and synthesis prompts unchanged
- optional: move new NKOD prompts here only if they become large enough to justify separation

Recommended hackathon choice:

- keep NKOD prompts in `apps/summarizer/src/enrich.py`

Reason:

- reduces file churn and avoids re-splitting prompt ownership mid-hackathon

### `apps/summarizer/src/nkod.py`

New module.

Responsibilities:

- build SPARQL queries for NKOD metadata search
- execute SPARQL requests
- normalize bindings into grouped dataset candidates

Recommended public functions:

- `build_search_terms(claim_task: dict, base_summary_md: str) -> list[str]`
- `build_nkod_query(search_terms: list[str], limit: int) -> str`
- `run_sparql_query(query: str) -> dict`
- `search_nkod_datasets(claim_task: dict, base_summary_md: str, limit: int = 12) -> list[dict]`
- `group_candidate_bindings(bindings: list[dict]) -> list[dict]`

Implementation notes:

- use `urllib.request` from stdlib first to avoid adding dependencies
- request `application/sparql-results+json`
- keep timeout small and failures soft
- log the full query only at debug-like verbosity if needed

### `apps/summarizer/src/dataset_fetch.py`

New module.

Responsibilities:

- choose best fetch target from candidate distributions
- fetch file-based distributions
- keep download size and timeout bounded

Recommended public functions:

- `choose_distribution(candidate: dict) -> dict | None`
- `download_distribution(choice: dict, workspace: str) -> dict | None`
- `artifact_dir_for_dataset(workspace: str, dataset_iri: str) -> str`

Implementation notes:

- support only direct downloadable file URLs in phase 1
- skip API-only and endpoint-only datasets in the first iteration unless trivially fetchable
- support formats: CSV, JSON, JSONL, XML, TXT, TSV
- reject binaries and oversized payloads early

### `apps/summarizer/src/dataset_prepare.py`

New module.

Responsibilities:

- transform raw artifacts into small prepared snippets for Haiku
- preserve record locators

Recommended public functions:

- `prepare_artifact_for_claim(artifact: dict, selection: dict) -> dict | None`
- `prepare_csv_artifact(path: str, selection: dict) -> dict`
- `prepare_json_artifact(path: str, selection: dict) -> dict`
- `prepare_xml_artifact(path: str, selection: dict) -> dict`
- `prepare_text_artifact(path: str, selection: dict) -> dict`

Implementation notes:

- do not try to be smart across all formats in v1
- produce compact previews only
- include record locators such as row number, JSON path, or XML item index
- cap the preview size aggressively

## Prompt Plan

### 1. NKOD Topic Identification Prompt

Location:

- `apps/summarizer/src/enrich.py`

Purpose:

- take the base synthesized summary only
- emit claim tasks suitable for dataset lookup

Tool contract:

- use a `submit_nkod_topics` tool with array input

Fields per topic:

- `claim_id`
- `section`
- `claim`
- `search_query`
- `keywords`

Rules:

- focus on measurable or official-data-friendly claims
- skip purely argumentative or rhetorical claims
- skip purely procedural notes

### 2. NKOD Dataset Selection Prompt

Location:

- `apps/summarizer/src/enrich.py`

Purpose:

- inspect candidate metadata only
- select 4 to 8 datasets for the run

Tool contract:

- use a `submit_nkod_selection` tool

Fields per selection:

- `claim_id`
- `dataset_iri`
- `selected_distribution_iri`
- `selection_reason`
- `expected_locator_type`
- `expected_fields`

Rules:

- use the base synthesized summary, not the web-enriched summary
- prefer structured downloadable formats
- avoid duplicate near-identical datasets
- if fewer than 4 usable candidates exist, return the best available and note the gap

### 3. Haiku NKOD Evidence Prompt

Location:

- `apps/summarizer/src/enrich.py`

Purpose:

- read only prepared artifact context
- emit concise evidence with explicit references

Expected output fields:

- `claim_id`
- `section`
- `claim`
- `evidence_text`
- `supports_claim`
- `confidence`
- `dataset_iri`
- `dataset_title`
- `distribution_url`
- `item_id`
- `locator`

Rules:

- no guessing beyond supplied records
- every fact must tie to a concrete locator
- if nothing useful appears, return no evidence rather than speculation

### 4. Sonnet NKOD Injection Prompt

Location:

- `apps/summarizer/src/enrich.py`

Purpose:

- take the already web-enriched summary
- inject only NKOD-derived context

Rules:

- preserve existing markdown and web context as-is
- preserve `[U{id}]` references
- only add new NKOD `<details>` blocks
- cite NKOD sources using `[D1]`, `[D2]`, ...
- append a dedicated NKOD source list if needed

## Data Shapes

Use plain dicts in the hackathon version unless validation becomes necessary.

### Claim Task

```json
{
  "claim_id": "c1",
  "section": "Klíčová témata / Rozpočet",
  "claim": "...",
  "search_query": "...",
  "keywords": ["...", "..."]
}
```

### NKOD Candidate

```json
{
  "claim_id": "c1",
  "dataset_iri": "...",
  "title": "...",
  "description": "...",
  "publisher": "...",
  "landing_page": "...",
  "distributions": [
    {
      "distribution_iri": "...",
      "title": "...",
      "download_url": "...",
      "access_url": "...",
      "media_type": "text/csv",
      "format": "CSV",
      "byte_size": 12345
    }
  ],
  "score": 0.84
}
```

### Selection

```json
{
  "claim_id": "c1",
  "dataset_iri": "...",
  "selected_distribution_iri": "...",
  "selection_reason": "...",
  "expected_locator_type": "csv_row",
  "expected_fields": ["rok", "částka"]
}
```

### Downloaded Artifact

```json
{
  "dataset_iri": "...",
  "dataset_title": "...",
  "distribution_iri": "...",
  "distribution_url": "...",
  "media_type": "text/csv",
  "artifact_path": "/workspace/nkod/.../data.csv"
}
```

### Prepared Context

```json
{
  "claim_id": "c1",
  "dataset_iri": "...",
  "dataset_title": "...",
  "distribution_url": "...",
  "prepared_path": "/workspace/nkod/.../prepared.json",
  "preview": [
    {
      "record_locator": {"row": 18},
      "record_text": "rok=2025; castka=2400000000"
    }
  ]
}
```

### NKOD Source Item

```json
{
  "ref_id": "D1",
  "claim_id": "c1",
  "dataset_iri": "...",
  "dataset_title": "...",
  "publisher": "...",
  "distribution_url": "...",
  "landing_page": "...",
  "item_id": null,
  "locator": {"type": "csv_row", "row": 18},
  "evidence_text": "..."
}
```

## Artifact Layout

Use a dedicated NKOD subdirectory inside the summarizer workspace.

Recommended layout:

```text
<workspace>/
  nkod/
    candidates.json
    selections.json
    sources.json
    dataset_<hash>/
      raw.*
      prepared.json
```

CLI output:

- `/out/nkod_sources.json`

Hackathon recommendation:

- also write workspace-local debug artifacts for easier inspection during demos

## Concrete Execution Order

### Step 1: Wire the new pass without real NKOD logic

Files:

- `apps/summarizer/src/summarize.py`
- `apps/summarizer/src/cli.py`
- `apps/summarizer/src/enrich.py`

Tasks:

- add `run_nkod_enrichment(...)` stub returning `(web_enriched_md, [])`
- call it from `run_summarizer_agent(...)`
- write `nkod_sources.json`

Exit criteria:

- summarizer still runs end to end
- a new empty `nkod_sources.json` is produced

### Step 2: Add NKOD topic extraction and candidate search

Files:

- `apps/summarizer/src/enrich.py`
- `apps/summarizer/src/nkod.py`

Tasks:

- add NKOD topic-identification prompt + tool schema
- implement SPARQL query runner
- return grouped candidates
- write `candidates.json` for inspection

Exit criteria:

- given a real summary, the step produces claim tasks and candidate datasets

### Step 3: Add Sonnet selection of 4 to 8 datasets

Files:

- `apps/summarizer/src/enrich.py`

Tasks:

- add dataset-selection prompt + tool schema
- constrain output to 4..8 selections when possible
- write `selections.json`

Exit criteria:

- selected datasets are reasonable and inspectable

### Step 4: Add fetch layer for file-based datasets

Files:

- `apps/summarizer/src/dataset_fetch.py`

Tasks:

- implement distribution choice
- download raw dataset artifacts safely
- skip unsupported formats with logs

Exit criteria:

- at least one CSV or JSON dataset can be downloaded into the workspace

### Step 5: Add preparation layer

Files:

- `apps/summarizer/src/dataset_prepare.py`

Tasks:

- parse CSV and JSON first
- add light XML handling if time permits
- write `prepared.json` with compact records and locators

Exit criteria:

- prepared artifacts are small enough for Haiku prompts

### Step 6: Add Haiku evidence extraction

Files:

- `apps/summarizer/src/enrich.py`

Tasks:

- call Haiku once per prepared artifact
- capture returned evidence dicts
- build `nkod_sources.json`

Exit criteria:

- step returns at least some dataset-backed evidence with locators

### Step 7: Add Sonnet NKOD injection

Files:

- `apps/summarizer/src/enrich.py`

Tasks:

- inject NKOD context into the already web-enriched summary
- append NKOD references if needed

Exit criteria:

- final summary contains new NKOD `<details>` blocks and `[D]` references

### Step 8: Optional persistence wiring

Files:

- `apps/api/internal/summary/persist.go`
- `apps/api/internal/workflow/summary_workflow.go`

Tasks:

- copy `nkod_sources.json` back to workspace
- persist entries as `source_type = "nkod"`

Recommendation:

- only do this if enough time remains after the summarizer-side feature works

## Failure Handling Rules

- NKOD failure must not fail the whole summarizer job
- if topic extraction fails, return original web-enriched summary unchanged
- if SPARQL fails, log warning and skip NKOD
- if fewer than 4 usable datasets exist, continue with fewer
- if all downloads fail, continue with no NKOD injection
- if injection fails, fall back to the web-enriched summary

## Testing Plan

### Manual Test Cases

1. summary with obvious numeric claims and at least one public CSV dataset
2. summary with no NKOD-friendly claims
3. candidate datasets found but all distributions unsupported
4. mixed useful and unusable datasets
5. NKOD endpoint timeout

### Expected Verifications

- `summary.md` still exists on success
- `web_sources.json` still behaves exactly as before
- `nkod_sources.json` is written even if empty
- added NKOD blocks reference `[D1]`, `[D2]` only when real sources exist
- base summary, not web-enriched text, is used for NKOD discovery prompts

## Recommended Build Order For The Repo

1. add stub pass and CLI output
2. add `nkod.py`
3. add selection prompt
4. add `dataset_fetch.py`
5. add `dataset_prepare.py`
6. add Haiku extraction
7. add Sonnet injection
8. only then consider API persistence work

## Definition Of Done

The hackathon version is done when:

- the summarizer still produces the current web-enriched summary
- the summarizer also produces `nkod_sources.json`
- NKOD discovery uses the base synthesized summary
- the new step selects between 4 and 8 datasets when possible
- at least CSV and JSON distributions can produce NKOD evidence
- Sonnet can inject NKOD context into the final summary without breaking existing web context
