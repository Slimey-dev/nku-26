# Summarizer NKOD Search Tool Design

## Goal

Design a lightweight local search tool for the NKOD extraction step so Haiku can inspect downloaded datasets more granularly than the current static preview scoring allows.

This is intended as a follow-up to the current NKOD implementation, not a redesign of the whole summarizer pipeline.

## Why Add A Search Tool

The current NKOD flow does this after dataset selection:

1. download one dataset distribution
2. prepare a bounded preview with heuristic scoring
3. send the preview to Haiku for extraction

This works, but the preview selection is still heuristic. A local search tool would let Haiku actively look for claim-relevant rows or records inside the prepared artifact.

The main benefit is that claim relevance often becomes obvious only after inspecting the actual dataset content.

## Intended Role In The Pipeline

The tool should be used only after:

- Sonnet has selected a small set of datasets
- Python has downloaded the chosen distribution
- Python has normalized the artifact into a searchable local representation

The tool should not replace:

- NKOD metadata search
- Sonnet dataset selection
- Python download and normalization

So the flow becomes:

1. Sonnet identifies NKOD-worthy claims
2. Python searches NKOD metadata
3. Sonnet selects datasets
4. Python downloads and normalizes each dataset
5. Haiku searches the local prepared artifact using a dedicated tool
6. Haiku returns evidence with explicit locators

## High-Level Approach

Use a Python-backed tool, not raw shell `grep` over original files.

Reason:

- CSV and TSV are grep-friendly, but JSON and XML are not
- we want format-aware locators, not just text lines
- we want bounded results and stable result shapes
- we want the same tool contract for all supported file types

The implementation can still use grep-like matching internally for text-heavy artifacts, but the external interface should stay structured.

## Design Principles

- keep the current web flow unchanged
- keep NKOD as a separate additive step
- do not expose huge raw files to Haiku
- always return bounded, structured matches
- always return locators Haiku can cite back in evidence
- support iterative querying by Haiku in one extraction conversation

## Proposed Tool Name

`search_dataset`

This would be registered only for the NKOD Haiku extraction step.

## Tool Contract

### Inputs

```json
{
  "prepared_path": "/work/.../nkod/dataset_x/prepared.json",
  "query": "dotace 2400000000",
  "mode": "contains",
  "field_names": ["částka", "program"],
  "limit": 10
}
```

### Required Fields

- `prepared_path`
- `query`

### Optional Fields

- `mode`
  - `contains`
  - `regex`
  - `numeric`
  - `field`
- `field_names`
- `limit`

### Output Shape

```json
{
  "matches": [
    {
      "locator": {"type": "csv_row", "row": 24},
      "matched_text": "Stát=Celkem; ... Celkem=136010,340",
      "matched_fields": {
        "Stát": "Celkem",
        "Celkem": "136010,340"
      },
      "score": 8.5
    }
  ],
  "truncated": false,
  "total_matches": 1
}
```

## Search Modes

### `contains`

Use case:

- keyword lookup
- phrase lookup
- general row discovery

Behavior:

- case-insensitive substring search
- split multi-word queries into tokens
- rank by number of matched tokens

### `regex`

Use case:

- pattern matching for identifiers, structured numbers, or codes

Behavior:

- Python regex over normalized `record_text`
- reject expensive or invalid regex patterns safely

### `numeric`

Use case:

- finding rows with target numbers from the claim

Behavior:

- normalize separators in numbers
- compare both raw and compact numeric forms
- useful for amounts like `2,4 miliardy`, `2400000000`, `136010,340`

### `field`

Use case:

- field-specific lookup in CSV/JSON/XML-derived records

Behavior:

- search within known extracted fields where available
- if field data is absent, fall back to text matching but keep the mode explicit

## Prepared Artifact Changes Needed

The current `prepared.json` stores:

- metadata
- `preview`

That is enough for the static approach, but not ideal for iterative search.

For the search tool, we should extend the prepared artifact to store a bounded searchable record set, for example:

```json
{
  "dataset_iri": "...",
  "dataset_title": "...",
  "prepared_path": "...",
  "records": [
    {
      "locator": {"type": "csv_row", "row": 24},
      "record_text": "Stát=Celkem; ...",
      "fields": {
        "Stát": "Celkem",
        "Celkem": "136010,340"
      }
    }
  ],
  "preview": [...]
}
```

Recommendation:

- keep `preview` for compatibility and quick inspection
- add `records` as the searchable payload for the tool
- cap the number of searchable records aggressively in v1

## Bounding Strategy

To keep Haiku interactions cheap and safe:

- cap returned matches per call, default `limit=10`
- cap stored searchable records per prepared file, for example `200` or `500`
- cap `matched_text` length per result
- avoid loading very large raw artifacts into the tool repeatedly; search only prepared files

## Format Handling

### CSV / TSV

Best-supported format.

Prepared record should include:

- row locator
- flattened field map
- joined `record_text`

### JSON / JSONL

Prepared record should include:

- JSON path locator
- object fields when the record is a dict
- flattened JSON string as `record_text`

### XML

Prepared record should include:

- XML item index or node path
- tag name
- flattened text content

### Plain Text

Prepared record should include:

- line number locator
- text line as `record_text`

## Haiku Usage Pattern

Instead of one-shot extraction from a fixed preview, Haiku should be allowed to iterate:

1. inspect claim + dataset metadata + maybe initial preview
2. call `search_dataset` with a number or key phrase
3. inspect returned matches
4. optionally call `search_dataset` again with refined terms
5. produce final evidence with locator

Example queries Haiku might issue:

- `2400000000`
- `dotace`
- `rozpočet program částka`
- `mode=field, field_names=["částka", "rok"]`

## Prompt Changes Needed

The NKOD extraction prompt should be updated so Haiku knows it may use the search tool.

Add instructions like:

- first inspect the prepared artifact metadata
- if the relevant row or record is not obvious, use `search_dataset`
- prefer searching for numeric values, identifiers, or field names from the claim
- only cite evidence that appears in the returned matches

## Suggested Implementation Path

### Step 1

Extend `apps/summarizer/src/dataset_prepare.py` so `prepared.json` includes a bounded `records` array, not just `preview`.

### Step 2

Add a new helper module, for example:

- `apps/summarizer/src/dataset_search.py`

With functions:

- `load_prepared_records(prepared_path: str) -> list[dict]`
- `search_prepared_records(prepared_path: str, query: str, mode: str = "contains", field_names: list[str] | None = None, limit: int = 10) -> dict`

### Step 3

Expose `search_dataset` to the NKOD Haiku extraction step in `apps/summarizer/src/enrich.py`.

### Step 4

Keep the existing preview scoring as a fallback seed, but let Haiku refine with searches.

## Recommendation On Static Scoring

Do not remove static scoring entirely.

Keep it for:

- initial dataset ranking
- initial preview ordering
- fallback behavior when Haiku does not use the tool effectively

But shift the final evidence-finding burden toward the search tool.

This gives a better balance:

- Python narrows the space
- Haiku performs claim-aware search
- Sonnet stays out of raw data handling

## Definition Of Done For This Follow-Up

The search-tool follow-up is good enough when:

- Haiku can search prepared NKOD artifacts without reading whole files
- results include structured locators
- the tool works for CSV and JSON first
- the existing NKOD flow still works when the tool is not used
- prompt token usage stays bounded
