# Open Data Roadmap

## Goal

Deliver two public open-data endpoints based on the target shapes in `scratch/jednani.json` and `scratch/poslanci.json`:

- `jednani`: one record per PSP session
- `poslanci`: party-grouped member listing for the current term

Build them as one shared program with a common parliamentary reference layer, but implement them in a staged order.

## Locked Decisions

- `poslanci[].misto_v_psp` means seat number
- `jednani` is modeled per session, not per session-day
- party grouping should use the current parliamentary club as the public grouping key; keep candidate party separately as source metadata
- `nehlasovalo` should mean logged in but no voting button pressed, excluding excused and excluding not-logged-in members

## Why One Combined Program

Both endpoints depend on the same canonical facts:

- people and member identity
- terms and current term scope
- party/club normalization
- electoral regions
- seat assignments
- parliamentary organizations and roles
- session, agenda, speech, and vote relationships

The shared foundation is partly present in the current schema and ingest flow, but not yet rich enough to support both exports cleanly.

## Current State

### Already Present In The App

- sessions, session days, agenda items, utterances, votes, vote totals, ballots
- members, candidate party, electoral region, profile URL
- member affiliations and seat assignments
- optional speech fields already anticipated in the DB: `started_at`, `ended_at`, `audio_url`, `video_ref`, `political_party`, `duration_seconds`

Relevant files:

- `apps/api/internal/db/queries/parliamentary.sql`
- `apps/api/internal/db/queries/members.sql`
- `migrations/20260221143000_schuze_platform.sql`
- `migrations/20260307122000_member_term_context.sql`

### Main Gaps

- no full PSP organization model for committees, commissions, delegations, and chamber functions
- no stable public grouping layer for club vs candidate party
- incomplete agenda linkage for every utterance and vote
- no endpoint-ready read models for the exact JSON payloads
- no open-data bundle metadata or validation layer

## Source Strategy

### Primary Structured Sources

Prefer official PSP open data wherever possible:

- `Poslanci a osoby` for people, orgs, functions, memberships, regions, candidate party, photo rules
- `Schůze` for sessions and agenda items
- `Stenozáznamy` for turn metadata and agenda linkage
- `Hlasování` for vote metadata, totals, ballots, and vote-turn links

### Secondary Sources

- PSP HTML for transcript text, audio/video links, and fallback extraction
- Hlídač státu for speech enrichment such as duration and topic labels

### Principle

- use PSP open data for structure
- use existing HTML scraping for text/media gaps
- use Hlídač only as enrichment, not as the primary source of record

## Shared Data Model Work

Add or formalize the following concepts:

- `organizations`: PSP organs with type, parent, label, abbreviation, term scope
- `organization_types`: committee, commission, delegation, club, chamber role, region, candidate list, etc.
- `organization_functions`: chair, vice-chair, member, verifier, and related roles
- `member_organization_memberships`: person-to-organization membership with validity dates
- `member_organization_functions`: person-to-function assignment with validity dates
- `party_groups`: normalized public grouping entity for endpoint output
- endpoint-oriented SQL views or read models for `poslanci` and `jednani`

## Public Semantics

### Party Grouping

Use the current parliamentary club as the public grouping basis for `poslanci` and for party labels where a current public-facing grouping is needed.

Also retain:

- candidate party from PSP source data
- historical club affiliation with valid-from and valid-to dates

This gives a stable public export while preserving source provenance.

### `nehlasovalo`

Use the strict PSP interpretation:

- includes members who were logged in and did not press any voting button
- does not include excused members
- does not include not-logged-in members

Keep excused and not-logged counts in internal storage even if they are not exposed directly in the public payload.

## Field Mapping

### Endpoint: `poslanci`

Source shape: `scratch/poslanci.json`

- `strany[].nazev`: normalized current club display name
- `strany[].zkratka`: club abbreviation or normalized public abbreviation
- `poslanci[].jmeno`: member first name
- `poslanci[].prijmeni`: member surname
- `poslanci[].misto_v_psp`: seat number from seat assignments
- `poslanci[].foto_url`: constructed from PSP open-data photo rule
- `poslanci[].kraj`: electoral region
- `poslanci[].role`: chamber-level roles and optionally executive role labels
- `poslanci[].vybory`: memberships in organizations typed as committees
- `poslanci[].komise`: memberships in organizations typed as commissions
- `poslanci[].delegace`: memberships in organizations typed as delegations

### Endpoint: `jednani`

Source shape: `scratch/jednani.json`

- `id`: stable session identifier
- `datum`: first day of the session
- `cas_zacatku`, `cas_konce`: session-level start and end times from PSP session and steno data
- `cislo_schuze`: session number
- `predseda`: inferred chair/presiding person for the session opening
- `body_jednani[].cislo_bodu`: agenda number
- `body_jednani[].nazev`: agenda title
- `body_jednani[].recnici[].jmeno`: speaker full name
- `body_jednani[].recnici[].strana`: party/club label valid at speech time
- `body_jednani[].recnici[].delka_projevu`: Hlídač duration or computed duration fallback
- `body_jednani[].recnici[].prepis`: transcript text
- `hlasovani[].cislo_hlasovani`: vote number within session
- `hlasovani[].cislo_bodu`: agenda number for the vote, default `0` for procedural votes
- `hlasovani[].nazev`: vote title
- `hlasovani[].pro`, `proti`, `zdrzel_se`: vote totals
- `hlasovani[].nehlasovalo`: logged in but no button pressed
- `hlasovani[].vysledek`: normalized public result label
- `zaznam.audio_url`: session-level PSP audio index URL
- `zaznam.zapis_url`: session-level stenographic index URL

## Implementation Order

### Phase 1: Shared PSP Reference Layer

- import PSP `Poslanci a osoby`
- persist organizations, organization types, functions, memberships, function assignments
- normalize current club and candidate party handling
- add photo URL construction logic

Outcome:

- one clean reference layer for members, clubs, regions, roles, committees, commissions, and delegations

### Phase 2: `poslanci` Read Model And Endpoint

- build SQL/read model for current-term grouped member export
- expose exact `poslanci` endpoint payload
- verify seat number, region, photo, roles, and org memberships

Outcome:

- ship the lower-risk endpoint first

### Phase 3: Deepen Session / Speech / Vote Linking

- import PSP `Schůze`, `Stenozáznamy`, and `Hlasování` more completely
- improve utterance-to-agenda and vote-to-agenda linkage
- preserve vote-turn linkage and session timing metadata
- define as-of-date club mapping for speeches and votes

Outcome:

- session data becomes structurally reliable instead of scraper-only

### Phase 4: Speech Enrichment And Media

- enrich speeches with Hlídač duration and topic where available
- retain current PSP HTML scraping for transcript text
- add extraction/persistence for session-level and speech-level media URLs as needed

Outcome:

- `jednani` gets better speech metadata without over-relying on scraping

### Phase 5: `jednani` Read Model And Endpoint

- build session-oriented export model
- emit one object per session
- group speeches under agenda items
- group votes under the same session with `cislo_bodu` mapping

Outcome:

- ship the second endpoint with consistent session semantics

### Phase 6: Packaging And Validation

- add schema fixtures and contract tests for both payloads
- optionally add downloadable open-data bundles
- optionally validate bundles with Frictionless

Outcome:

- open data becomes testable and externally consumable beyond HTTP only

## Detailed Build Tasks

### DB And Ingestion

- add migrations for PSP organizations and role membership structures
- extend ingest workflows to load `Poslanci a osoby`
- add import logic for `schuze`, `steno`, and `hl-*` source files if not already covered
- preserve raw source identifiers for traceability
- keep current scraper outputs as fallback rather than as the canonical structure layer

### Query Layer

- add SQL queries only in `apps/api/internal/db/queries/*.sql`
- generate sqlc after query additions
- create read models dedicated to endpoint shapes instead of reconstructing everything in handlers

### API Contract

- define both endpoint schemas in `apps/api/openapi/openapi.yaml`
- keep OpenAPI as source of truth
- use explicit nullability and ordering rules

### Testing

- add schema fixture tests against `scratch/poslanci.json` and `scratch/jednani.json`
- add data mapping tests for party grouping, seat number, and org filtering
- add session-level tests for procedural votes and missing agenda number fallback to `0`

## Recommended Public Rules

### Ordering

- `poslanci`: sort groups by public importance or stable abbreviation, members by seat number ascending then surname
- `jednani`: sort sessions by session number descending or date descending, agenda items by agenda number, speeches by utterance order, votes by vote number

### Fallbacks

- missing agenda number on a vote -> `0`
- missing party at speech time -> current club if valid history is missing, else candidate party, else empty string
- missing speech duration -> `null` internally, omit or expose `0` only if contract explicitly requires a number

### Provenance

Retain source URLs internally and expose source URLs where they are part of the public contract.

## Definition Of Done

### `poslanci`

- grouped by current parliamentary club
- includes seat number, photo URL, region, roles, committees, commissions, and delegations
- backed primarily by PSP structured data

### `jednani`

- one record per session
- includes agenda items, speaker text, vote summaries, start/end times, and source links
- uses PSP structured data for linkage and scraper/media fallback only where necessary

### Shared Quality Bar

- endpoint contracts match the target shapes
- importer logic is documented and reproducible
- tests cover mapping rules and edge cases
- source provenance remains traceable

## Execution Recommendation

Build both under one roadmap, but execute in this order:

1. shared reference layer
2. `poslanci` endpoint
3. deeper session/vote/steno linkage
4. `jednani` endpoint
5. validation and packaging
