# Summarizer NKOD Fact-Check Plan

## Goal

Add a second external-evidence lane to the summarizer so session summaries can be enriched and fact-checked with official Czech open-data datasets from NKOD, while preserving the current web-research lane.

The intended result is a two-step external enrichment flow:

- `nkod`: official dataset evidence discovered through NKOD metadata and fetched from dataset distributions or data services
- `web`: the existing web-research enrichment path, kept as-is

## Locked Decisions

- NKOD does not replace web search; it is an extra step after the current web-search pass
- NKOD does not get special weighting during merge in the first implementation
- Sonnet should not read full dataset contents directly when avoidable
- Sonnet selects a bounded dataset set; Haiku workers extract evidence from prepared dataset slices
- NKOD dataset lookup runs after the web-search lane
- NKOD lookup receives the base synthesized summary before any web enrichment so dataset discovery stays unbiased by web context
- NKOD dataset selection must return at least 4 and at most 8 datasets per run
- do not refactor the existing web-search flow just to fit NKOD
- do not unify NKOD and web source structures during the hackathon implementation
- references must be explicit and machine-readable at both dataset and item level whenever possible
- the existing summarizer pipeline should be extended, not replaced with a separate independent workflow

## Why This Fits The Current Pipeline

The current summarizer already uses a hierarchical pattern in `apps/summarizer/src/summarize.py` and `apps/summarizer/src/enrich.py`:

- Haiku extracts chunk briefings
- Sonnet synthesizes the session summary
- Sonnet identifies enrichment topics
- Haiku researches those topics
- Sonnet merges research back into the summary

The NKOD lane can reuse the same orchestration style while staying separate from the existing web lane:

- Sonnet identifies checkable claims
- Haiku researches the web first
- Python queries NKOD metadata using the base summary context, not the web-enriched summary
- Sonnet selects a bounded dataset set for the run
- Python fetches and preprocesses selected datasets
- Haiku extracts compact claim-relevant evidence with explicit references
- Sonnet receives the existing web-enriched summary plus the new NKOD evidence and injects extra NKOD context

## Target Architecture

### Current Flow

1. Pass 1: Haiku chunk extraction
2. Pass 2: Sonnet session synthesis
3. Pass 3: web enrichment
4. Pass 4: NKOD enrichment

### Proposed Flow

1. Pass 1: Haiku chunk extraction
2. Pass 2: Sonnet session synthesis
3. Pass 3: existing web enrichment remains unchanged
4. Pass 4a: Sonnet identifies NKOD-relevant claims from the base summary
5. Pass 4b: Python searches NKOD SPARQL using those claims and the base summary only
6. Pass 4c: Sonnet selects between 4 and 8 NKOD datasets for the run from the returned metadata
7. Pass 4d: Python fetches and preprocesses the selected datasets into bounded local artifacts
8. Pass 4e: Haiku extracts NKOD evidence from prepared artifacts in parallel
9. Pass 4f: Sonnet injects NKOD context into the already web-enriched summary

This keeps the existing web path intact and adds one new NKOD step after it.

## NKOD Injection Semantics

### Evidence Treatment

- `web` output remains whatever the current enrichment step already produces
- `nkod` is an additive follow-up context source, not a replacement for the web pass
- if NKOD and web evidence agree, Sonnet may mention both
- if NKOD and web evidence conflict, Sonnet should describe the conflict neutrally

### Injection Behavior

- NKOD context is inserted as new `<details>` blocks near relevant claims or paragraphs
- the existing web-enriched summary format stays untouched except for these extra NKOD blocks
- use NKOD references in the markdown, for example `[D1]`, `[D2]`
- keep NKOD source listing separate from any existing web source output during the hackathon implementation

Example shape:

```markdown
<details>
<summary>Kontext k tvrzení</summary>

Oficiální datová sada uvádí, že ... [D1].

</details>
```

## New Runtime Responsibilities

### Sonnet

Sonnet should be used for:

- identifying which claims deserve verification or context
- choosing a bounded set of NKOD datasets from metadata returned by Python
- deciding where NKOD context should be injected into the final summary
- resolving conflicts and expressing confidence carefully

Sonnet should not be used for:

- reading full raw datasets
- scanning large CSV or JSON dumps line by line
- brute-force searching inside large fetched artifacts

### Haiku

Haiku should be used for:

- extracting compact evidence from bounded prepared dataset slices
- returning explicit, structured references with every extracted fact

### Python

Python should be used for:

- NKOD SPARQL queries
- distribution selection and dataset fetching
- format-aware preprocessing and chunking of dataset artifacts
- lightweight search, indexing, filtering, and row or record localization

This is preferable to raw grep because many datasets will need per-format parsing and bounded context generation before they are safe to hand to Haiku.

## Planned Module Boundaries

The hackathon version should keep the existing web enrichment code mostly untouched and add one new NKOD follow-up path.

### Existing Files To Extend

- `apps/summarizer/src/enrich.py`
- `apps/summarizer/src/agent.py`
- `apps/summarizer/src/summarize.py`

### Proposed New Modules

- `apps/summarizer/src/nkod.py`
  - SPARQL query construction and response normalization
- `apps/summarizer/src/dataset_fetch.py`
  - distribution resolution, dataset download, service access, caching, and size guards
- `apps/summarizer/src/dataset_prepare.py`
  - transform raw CSV, JSON, XML, RDF-ish payloads into bounded extraction artifacts

### Proposed Function Boundaries

In `apps/summarizer/src/enrich.py`:

- keep the existing web enrichment functions unchanged where possible
- `identify_nkod_topics(client, base_summary_md) -> list[ClaimTask]`
- `collect_nkod_candidates(base_summary_md, claim_tasks) -> list[NKODSearchResult]`
- `select_nkod_datasets(client, base_summary_md, claim_tasks, candidates) -> list[DatasetSelection]`
- `collect_nkod_evidence(client, selections, workspace) -> list[dict]`
- `inject_nkod_context(client, web_enriched_md, nkod_evidence) -> str`
- `run_nkod_enrichment(client, base_summary_md, web_enriched_md, workspace) -> tuple[str, list[dict]]`

In `apps/summarizer/src/nkod.py`:

- `search_nkod_datasets(claim: ClaimTask, base_summary_md: str, limit: int = 12) -> list[NKODDatasetCandidate]`
- `run_sparql_query(query: str) -> dict`
- `normalize_dataset_candidate(binding: dict) -> NKODDatasetCandidate`

In `apps/summarizer/src/dataset_fetch.py`:

- `choose_distribution(candidate: NKODDatasetCandidate) -> DistributionChoice | None`
- `fetch_distribution(choice: DistributionChoice, workspace: str) -> LocalDatasetArtifact`
- `fetch_data_service_snapshot(choice: DistributionChoice, claim: ClaimTask, workspace: str) -> LocalDatasetArtifact`

In `apps/summarizer/src/dataset_prepare.py`:

- `prepare_artifact_for_claim(artifact: LocalDatasetArtifact, claim: ClaimTask) -> PreparedDatasetContext`
- `slice_csv_rows(...)`
- `slice_json_records(...)`
- `slice_xml_nodes(...)`
- `slice_text_lines(...)`

## NKOD Data Contracts

The hackathon version only needs new NKOD-side structures. It does not need to unify NKOD and web payloads.

### Claim Task

Generated by Sonnet in Pass 3a.

```json
{
  "claim_id": "c1",
  "section": "Klíčová témata / Rozpočet",
  "claim": "Ministerstvo uvedlo, že objem dotace činí 2,4 miliardy Kč.",
  "search_query": "dotace 2,4 miliardy Kč rozpočet dataset",
  "evidence_need": "official_data",
  "keywords": ["dotace", "rozpočet", "2,4 miliardy Kč"],
  "priority": "high"
}
```

### NKOD Dataset Candidate

Produced by Python from SPARQL search results.

```json
{
  "claim_id": "c1",
  "dataset_iri": "https://data.gov.cz/zdroj/datová-sada/...",
  "title": "Rozpočet kapitoly ...",
  "description": "...",
  "publisher": "Ministerstvo financí",
  "keywords": ["rozpočet", "dotace"],
  "themes": ["economy"],
  "landing_page": "https://data.gov.cz/dataset?...",
  "distributions": [
    {
      "distribution_iri": "https://data.gov.cz/zdroj/distribuce/...",
      "title": "CSV",
      "access_url": "https://...",
      "download_url": "https://...",
      "media_type": "text/csv",
      "format": "CSV",
      "byte_size": 1234567,
      "is_data_service": false
    }
  ],
  "score": 0.84,
  "match_reasons": ["keyword: dotace", "publisher relevance"]
}
```

### Dataset Selection

Produced by Sonnet after reviewing candidate metadata only. Selection is made after the web lane has finished, but the input summary for selection remains the base synthesized summary without web enrichment.

```json
{
  "claim_id": "c1",
  "dataset_iri": "https://data.gov.cz/zdroj/datová-sada/...",
  "selected_distribution_iri": "https://data.gov.cz/zdroj/distribuce/...",
  "selection_reason": "Dataset likely contains the exact financial figure and is published by the relevant authority.",
  "expected_locator_type": "csv_row",
  "expected_fields": ["rok", "program", "částka"]
}
```

### Prepared Dataset Context

Produced by Python for Haiku consumption.

```json
{
  "claim_id": "c1",
  "dataset_iri": "https://data.gov.cz/zdroj/datová-sada/...",
  "dataset_title": "Rozpočet kapitoly ...",
  "distribution_url": "https://...",
  "media_type": "text/csv",
  "artifact_path": "/tmp/.../dataset.csv",
  "prepared_path": "/tmp/.../prepared.json",
  "record_count": 42,
  "preview": [
    {
      "record_locator": {"row": 18},
      "record_text": "rok=2025; program=...; castka=2400000000"
    }
  ]
}
```

### NKOD Evidence Item

Produced by Haiku and consumed by the NKOD injection step.

```json
{
  "claim_id": "c1",
  "section": "Klíčová témata / Rozpočet",
  "claim": "Ministerstvo uvedlo, že objem dotace činí 2,4 miliardy Kč.",
  "evidence_text": "Datová sada uvádí částku 2 400 000 000 Kč pro příslušný program v roce 2025.",
  "supports_claim": true,
  "confidence": 0.92,
  "dataset_iri": "https://data.gov.cz/zdroj/datová-sada/...",
  "dataset_title": "Rozpočet kapitoly ...",
  "distribution_url": "https://...",
  "item_id": null,
  "locator": {
    "type": "csv_row",
    "row": 18,
    "column_values": {
      "rok": "2025",
      "částka": "2400000000"
    }
  }
}
```

### NKOD Source Reference

This is the object written for NKOD-only references. It can be passed into prompts directly without forcing the web path to change.

```json
{
  "ref_id": "D1",
  "source_type": "nkod",
  "claim_id": "c1",
  "dataset_iri": "https://data.gov.cz/zdroj/datová-sada/...",
  "dataset_title": "Rozpočet kapitoly ...",
  "publisher": "Ministerstvo financí",
  "distribution_url": "https://...",
  "landing_page": "https://data.gov.cz/dataset?...",
  "item_id": null,
  "locator": {
    "type": "csv_row",
    "row": 18
  },
  "evidence_text": "Datová sada uvádí částku ..."
}
```

## NKOD Search Contract

The NKOD SPARQL endpoint is used only for metadata discovery. It returns datasets and distributions, not the business facts needed for fact-checking.

That means the contract for the NKOD search step is:

- input: the base synthesized summary plus claim tasks with keywords and Czech search queries
- output: ranked dataset candidates with enough metadata to choose fetchable distributions
- non-goal: directly proving the claim from the SPARQL results themselves

The NKOD search step must not receive the web-enriched summary or web findings as input.

### Minimum Metadata Needed From SPARQL

- dataset IRI
- title
- description
- publisher label or IRI
- keywords
- landing page
- distribution IRI
- distribution title
- `dcat:downloadURL`
- `dcat:accessURL`
- media type or format
- byte size when available

### Proposed SPARQL Result Shape

The exact query may change, but the binding shape should stay stable.

```json
{
  "head": {
    "vars": [
      "dataset",
      "title",
      "description",
      "publisher",
      "keyword",
      "landingPage",
      "distribution",
      "distributionTitle",
      "downloadURL",
      "accessURL",
      "mediaType",
      "format",
      "byteSize"
    ]
  },
  "results": {
    "bindings": [
      {
        "dataset": {"type": "uri", "value": "https://data.gov.cz/zdroj/datová-sada/..."},
        "title": {"type": "literal", "value": "Rozpočet kapitoly ...", "xml:lang": "cs"},
        "description": {"type": "literal", "value": "...", "xml:lang": "cs"},
        "publisher": {"type": "literal", "value": "Ministerstvo financí"},
        "keyword": {"type": "literal", "value": "dotace", "xml:lang": "cs"},
        "landingPage": {"type": "uri", "value": "https://data.gov.cz/dataset?..."},
        "distribution": {"type": "uri", "value": "https://data.gov.cz/zdroj/distribuce/..."},
        "distributionTitle": {"type": "literal", "value": "CSV"},
        "downloadURL": {"type": "uri", "value": "https://.../data.csv"},
        "accessURL": {"type": "uri", "value": "https://.../api"},
        "mediaType": {"type": "literal", "value": "text/csv"},
        "format": {"type": "literal", "value": "CSV"},
        "byteSize": {"type": "literal", "value": "1234567"}
      }
    ]
  }
}
```

### Search Heuristics

The first implementation should keep ranking simple and deterministic:

- title keyword matches
- description keyword matches
- publisher relevance when obvious from the claim
- preferred formats first: CSV, JSON, JSON-LD, XML
- penalize distributions that are too large or only expose human HTML pages
- penalize stale or distribution-less datasets

## Distribution Selection Rules

Python should choose the best concrete fetch path before Haiku is invoked.

### Preferred Order

1. direct `downloadURL` for structured machine-readable files
2. `accessURL` for documented data services or queryable endpoints
3. landing page only as a last resort, and only if a download link can be extracted deterministically

### Initial Format Support

The first implementation should explicitly support:

- CSV
- JSON
- JSON Lines
- XML
- plain text or TSV as light variants

RDF, TriG, or SPARQL-exposed source datasets should be deferred unless a trivial text-based extraction path is available.

### Safety Guards

- maximum download size per artifact
- maximum row or record count handed to Haiku
- request timeout and retry policy
- optional local caching by distribution URL hash
- explicit rejection of unknown binary formats in the first phase

## Prompt Responsibilities

The hackathon version only needs prompts for the new NKOD step.

### Sonnet Claim Selection Prompt

Purpose:

- identify claims that benefit from official data or external context
- emit `ClaimTask[]`

Rules:

- prefer claims with quantities, dates, vote results, official program names, legal identifiers, spending figures, or measurable outcomes
- ignore purely procedural notes
- write search keywords in Czech
- produce only NKOD-oriented claim tasks

### Sonnet NKOD Dataset Selection Prompt

Purpose:

- inspect NKOD candidate metadata only
- choose between 4 and 8 datasets for the whole run
- explain expected relevance and expected locator type

Rules:

- do not infer claim truth from metadata alone
- use the base synthesized summary, not the web-enriched summary
- prefer official publisher fit and structured downloadable distributions
- avoid selecting too many similar datasets for one claim
- if fewer than 4 good candidates exist, return the best available set and mark coverage gaps explicitly

### Haiku NKOD Extraction Prompt

Purpose:

- read prepared dataset slices only
- extract only claim-relevant facts
- return structured evidence plus explicit locators

Rules:

- never guess beyond provided rows or records
- every fact must include dataset-level reference fields
- include item-level locator when available: row number, JSON path, XML node id, record key, or similar
- if the prepared slice is insufficient, return `insufficient_evidence`

### Sonnet NKOD Injection Prompt

Purpose:

- take the already web-enriched summary and the new NKOD evidence
- inject only the new NKOD context into the summary

Rules:

- preserve all existing `[U{id}]` references
- preserve existing web context blocks as they are
- never invent `[D]` references not present in the supplied NKOD evidence objects
- if evidence is mixed or conflicting, say so neutrally
- insert NKOD evidence as compact `<details>` blocks near the relevant paragraph

## Persistence And API Impact

The current persistence layer in `apps/api/internal/summary/persist.go` stores `utterance` references and `web` references. The NKOD lane needs richer typed source metadata.

### Recommended Direction

- do not generalize `web_sources.json` during the hackathon
- write a separate NKOD source artifact, for example `nkod_sources.json`
- keep `source_type` values explicit, at least `utterance`, `web`, and `nkod`
- store NKOD-specific metadata inside `source_context`

### Minimum NKOD Source Context

```json
{
  "ref_id": "D1",
  "claim_id": "c1",
  "dataset_iri": "https://data.gov.cz/zdroj/datová-sada/...",
  "dataset_title": "Rozpočet kapitoly ...",
  "publisher": "Ministerstvo financí",
  "landing_page": "https://data.gov.cz/dataset?...",
  "distribution_url": "https://...",
  "item_id": null,
  "locator": {
    "type": "csv_row",
    "row": 18
  },
  "claim": "Ministerstvo uvedlo, že objem dotace činí 2,4 miliardy Kč.",
  "evidence_text": "Datová sada uvádí částku ...",
  "confidence": 0.92
}
```

### Expected Code Touchpoints

- `apps/summarizer/src/enrich.py`
- `apps/summarizer/src/cli.py`
- `apps/summarizer/src/summarize.py`
- `apps/api/internal/summary/persist.go`
- `apps/api/internal/workflow/summary_workflow.go`
- `apps/api/internal/httpapi/handlers.go`
- possibly `migrations/*` for any new `source_type` or metadata conventions

## Suggested Rollout Phases

### Phase 1: NKOD Search Foundation

- add `nkod.py`
- define `ClaimTask` and `NKODDatasetCandidate` shapes
- implement SPARQL search and metadata normalization from the base synthesized summary
- log candidate datasets without modifying the current web step

Exit criteria:

- one claim can reliably produce a ranked list of candidate datasets
- distribution metadata is normalized well enough for selection

### Phase 2: Dataset Selection And Fetching

- add Sonnet dataset selection step
- add distribution-choice logic
- implement safe fetching and local artifact storage

Exit criteria:

- selected datasets can be downloaded or queried deterministically
- the selection step returns between 4 and 8 datasets when enough candidates exist
- unsupported formats fail clearly without breaking the whole pass

### Phase 3: Prepared Artifact Extraction

- add dataset preparation helpers
- add Haiku extraction prompt and output schema
- produce first NKOD evidence items with locators

Exit criteria:

- Haiku returns evidence items with explicit dataset and locator metadata
- raw dataset size no longer leaks into Sonnet context

### Phase 4: NKOD Injection

- inject NKOD evidence into the already web-enriched summary
- emit typed `[D]` references in markdown
- write a separate NKOD source artifact

Exit criteria:

- summary contains stable NKOD evidence blocks and typed references
- the existing web output still works without structural changes

### Phase 5: Persistence And API Exposure

- persist `nkod` source references
- expose them through existing summary APIs
- ensure the UI can distinguish utterance, NKOD, and web sources

Exit criteria:

- API consumers can inspect dataset-level and item-level provenance

## Immediate Implementation Checklist

This document is intentionally one level above the build ticket list. The next implementation plan should break the work into concrete PR-sized steps.

That next plan should include:

- exact Python module list and public functions
- exact lightweight Python data models for claim, candidate, selection, artifact, evidence, and source reference
- exact SPARQL query templates and ranking rules
- artifact directory layout inside the summarizer workspace
- concurrency model for NKOD fetch and Haiku extraction workers
- migration and API changes for persisting `nkod` references
- test strategy for CSV, JSON, XML, and no-distribution edge cases

## Recommended Defaults For The Next Plan

- build NKOD inside the existing summarizer service, not as a separate service
- keep the current web enrichment entrypoint intact and add a follow-up NKOD step
- implement CSV and JSON first, XML second, RDF later
- persist a separate NKOD source artifact during the hackathon
- prefer deterministic Python ranking over model-only candidate ranking before Sonnet selection
