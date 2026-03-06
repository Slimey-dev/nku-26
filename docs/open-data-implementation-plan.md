# Open Data Implementation Plan

## Objective

Ship two public exports:

- `poslanci`
- `jednani`

using one shared parliamentary reference layer and a staged delivery plan.

## Delivery Strategy

## Current Ingestion Reality

- session ingest is now Hlídač-first and fast; it primarily populates utterances, speaker identity stubs, speech metadata, and party labels
- member roster enrichments such as seat number, region, committee memberships, commissions, delegations, and photo existence still need separate PSP roster/org ingestion
- because of that, early open-data endpoints should be able to degrade gracefully when only Hlídač-backed session data is present

### Milestone 1: Shared PSP Reference Layer

Goal: make member, club, seat, organization, and role data first-class in the DB.

Deliverables:

- schema for PSP organization types, organizations, functions, memberships, and function assignments
- ingest dataset contract extended to support those records
- persistence path in API ingest service
- source-of-truth mapping notes for current club vs candidate party

Exit criteria:

- DB can store committees, commissions, delegations, clubs, and chamber roles
- DB can store both organization membership and function-in-organization assignments
- no current ingestion flow breaks when the new arrays are absent

### Milestone 2: `poslanci` Export

Goal: deliver the lower-risk endpoint first.

Deliverables:

- OpenAPI schema for public `poslanci` endpoint
- SQL read model for current-term grouped export
- handler + response mapper
- tests for grouping, seat numbers, photos, and org filtering

Exit criteria:

- output matches `scratch/poslanci.json`
- party grouping uses current parliamentary club
- `misto_v_psp` is seat number

### Milestone 3: Session/Vote/Steno Linkage

Goal: strengthen structured linkage for `jednani`.

Deliverables:

- improved imports from PSP `schuze`, `steno`, and `hl-*`
- reliable agenda mapping for utterances and votes
- session-level timing derivation
- as-of-date club mapping for speeches and votes

Exit criteria:

- session structure no longer depends mainly on HTML heuristics
- votes and speeches resolve to agenda items consistently

### Milestone 4: `jednani` Export

Goal: deliver one public record per session.

Deliverables:

- OpenAPI schema for public `jednani` endpoint
- SQL/read model for session export
- normalization rules for `vysledek`, `predseda`, and `nehlasovalo`
- tests for procedural votes and missing agenda fallback to `0`

Exit criteria:

- output matches `scratch/jednani.json`
- `jednani` is per session
- `nehlasovalo` means logged in but no button pressed

### Milestone 5: Validation And Packaging

Goal: make the outputs stable and reproducible for external consumers.

Deliverables:

- schema fixtures for both payloads
- endpoint contract tests
- optional downloadable bundle metadata and Frictionless validation

## Immediate Build Queue

### Now

- [x] add PSP org/reference schema tables and SQL upserts
- [x] extend ingest dataset structs for org/reference payloads
- [x] persist those payloads safely even when empty
- [x] document phase-by-phase build plan and mapping rules

### Next

- [x] add scraper/importer support for PSP organization data
- [x] define public `poslanci` OpenAPI schema
- [x] build `poslanci` read queries and endpoint

### After `poslanci`

- [x] improve structured session/steno/vote linkage
- [x] define public `jednani` OpenAPI schema
- [x] build `jednani` read queries and endpoint

## Current Progress Snapshot

- shared PSP member/org reference storage is implemented and migrated
- `poslanci` is live and populated from PSP roster/org data
- `jednani` is live with session transcript output from Hlídač-backed ingest
- PSP vote list import is now wired into session ingest, so `jednani.hlasovani` is populated
- PSP day pages now enrich `jednani` with utterance-to-agenda linkage and session start/end timing
- the next main gap is mostly vote-title quality when PSP vote list labels are abbreviated/truncated at source

## Implementation Notes

### Party Semantics

- public grouping key: current parliamentary club
- retained source fields: candidate party, historical club affiliations

### Vote Semantics

- `nehlasovalo` = logged in, no button pressed
- internal storage should continue to preserve excused and not-logged counts separately

### Session Semantics

- one exported `jednani` item per session
- `datum` = first session day
- `audio_url` can remain a session-level index URL when speech-level URLs are uneven

## Suggested Execution Order

1. finish Milestone 1 foundation
2. build `poslanci`
3. deepen structured session imports
4. build `jednani`
5. add validation/package layer
