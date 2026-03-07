# Summarizer NKOD Search Tool Implementation Plan

## Goal

Add a local `search_dataset` tool for the NKOD Haiku extraction step so the model can inspect prepared dataset records iteratively instead of relying only on static preview scoring.

## Scope

- extend prepared NKOD artifacts with searchable `records`
- add a Python search helper over prepared artifacts
- expose `search_dataset` only inside the NKOD Haiku extraction loop
- keep the current web enrichment path unchanged
- keep the existing preview-scoring path as a fallback seed

## Files To Change

### `apps/summarizer/src/dataset_prepare.py`

- add bounded `records` payload to `prepared.json`
- store structured fields when available
- keep `preview` as top-ranked subset of `records`

### `apps/summarizer/src/dataset_search.py`

- new helper module for local prepared-artifact search
- implement `contains`, `regex`, `numeric`, and `field` modes
- return bounded, structured matches with locators

### `apps/summarizer/src/enrich.py`

- update NKOD extraction prompt to mention `search_dataset`
- replace one-shot Haiku extraction call with a small tool loop
- expose the local tool only for NKOD extraction
- pass a slim prepared-artifact summary to Haiku, not the full `records` payload

## Execution Plan

### Step 1: Extend prepared artifacts

- add `MAX_SEARCHABLE_RECORDS`
- emit `records` in `prepared.json`
- each record should include:
  - `locator`
  - `record_text`
  - `fields`
  - `score`
- `preview` becomes the top-ranked subset of `records`

### Step 2: Build search helper

- implement `search_prepared_records(prepared_path, query, mode, field_names, limit)`
- normalize matching behavior across CSV, JSON, XML, and text-derived records
- cap returned results and matched text length

### Step 3: Wire tool-enabled Haiku extraction

- register a custom `search_dataset` tool schema in the NKOD extraction function
- allow Haiku to call it multiple times in one response loop
- return tool results as `tool_result` messages until Haiku emits final JSON evidence

### Step 4: Keep fallback behavior intact

- if Haiku never calls the tool, extraction should still work from `preview`
- if the tool errors, return a bounded error payload and let Haiku continue
- NKOD pass must still fail soft and preserve the web-enriched summary

## Validation Plan

- run `py_compile` on summarizer sources
- smoke-test `dataset_search.py` directly against a prepared NKOD artifact
- verify prepared artifacts now contain `records`
- do not run the full AI summarizer flow yet

## Definition Of Done

- prepared NKOD artifacts contain searchable `records`
- local dataset search returns structured matches with locators
- NKOD Haiku extraction can use `search_dataset`
- web enrichment code path remains unchanged
