from __future__ import annotations

import json
import logging
import re
import time
import urllib.parse
import urllib.request
from urllib.error import URLError

log = logging.getLogger("summarizer")

NKOD_SPARQL_ENDPOINT = "https://data.gov.cz/sparql"
DEFAULT_TIMEOUT_SECONDS = 120
MAX_REQUEST_ATTEMPTS = 2
GENERIC_TERMS = {
    "data",
    "dataset",
    "ministerstvo",
    "ministerstva",
    "ministerstvo financí",
    "finance",
    "financí",
    "čr",
    "česká",
    "republika",
    "stát",
}
GENERIC_DATASET_PATTERNS = (
    "fiskální výhled",
    "konvergenční program",
    "makroekonom",
    "predikce",
    "výhled",
)
SPECIFIC_DATASET_PATTERNS = (
    "dotac",
    "rozpoč",
    "hlasov",
    "registr",
    "program",
    "výdaj",
    "příjem",
    "smluv",
    "veřejn",
)
DOMAIN_MISMATCH_PATTERNS = (
    ("spotřební daň", ("daň", "daně", "spotřební")),
    ("lih", ("lih", "alkohol")),
    ("tabák", ("tabák", "cigare", "kouřen")),
    ("import", ("import", "dovoz")),
    ("export", ("export", "vývoz")),
    ("kn ", ("celní", "kn", "kombinovaná nomenklatura")),
)


def _normalize_text(value: str) -> str:
    return re.sub(r"\s+", " ", value.lower()).strip()


def _extract_numeric_terms(text: str) -> list[str]:
    return re.findall(r"\d+[\d\s.,]*", text)


def _candidate_text(candidate: dict) -> str:
    return _normalize_text(
        " ".join(
            [
                candidate.get("title", ""),
                candidate.get("description", ""),
                candidate.get("publisher", ""),
                " ".join(candidate.get("keywords", [])),
            ]
        )
    )


def _relevance_terms(claim_task: dict) -> list[str]:
    terms: list[str] = []
    for raw in build_search_terms(claim_task, ""):
        normalized = _normalize_text(raw)
        if not normalized or normalized in GENERIC_TERMS:
            continue
        if len(normalized) < 4 and not any(ch.isdigit() for ch in normalized):
            continue
        if normalized not in terms:
            terms.append(normalized)
    claim = claim_task.get("claim", "")
    if isinstance(claim, str):
        for numeric in _extract_numeric_terms(claim):
            normalized = _normalize_text(numeric)
            if normalized and normalized not in terms:
                terms.append(normalized)
    return terms[:12]


def _query_terms(claim_task: dict, base_summary_md: str) -> list[str]:
    del base_summary_md

    terms = [
        term
        for term in _relevance_terms(claim_task)
        if not any(ch.isdigit() for ch in term)
    ]
    if terms:
        return terms[:6]

    fallback = []
    for term in build_search_terms(claim_task, ""):
        normalized = _normalize_text(term)
        if not normalized or normalized in GENERIC_TERMS:
            continue
        if any(ch.isdigit() for ch in normalized):
            continue
        fallback.append(normalized)
    return fallback[:6]


def _distribution_support_score(candidate: dict) -> float:
    best = 0.0
    for distribution in candidate.get("distributions", []):
        media_type = _normalize_text(distribution.get("media_type", ""))
        fmt = _normalize_text(distribution.get("format", ""))
        url = _normalize_text(
            distribution.get("download_url") or distribution.get("access_url") or ""
        )
        score = 0.0
        if distribution.get("download_url"):
            score += 0.5
        if any(
            token in media_type or token in fmt or token in url
            for token in ("csv", "json", "jsonl", "xml", "txt", "tsv")
        ):
            score += 0.5
        if distribution.get("byte_size"):
            score += 0.1
        best = max(best, score)
    return best


def _generic_dataset_penalty(candidate_text: str) -> float:
    return sum(1.5 for pattern in GENERIC_DATASET_PATTERNS if pattern in candidate_text)


def _specific_dataset_bonus(candidate_text: str) -> float:
    return sum(
        0.6 for pattern in SPECIFIC_DATASET_PATTERNS if pattern in candidate_text
    )


def _domain_mismatch_penalty(candidate_text: str, claim_text: str) -> float:
    penalty = 0.0
    for pattern, expected_terms in DOMAIN_MISMATCH_PATTERNS:
        if pattern in candidate_text and not any(
            term in claim_text for term in expected_terms
        ):
            penalty += 1.75
    return penalty


def build_search_terms(claim_task: dict, base_summary_md: str) -> list[str]:
    del base_summary_md  # reserved for future ranking tweaks

    terms: list[str] = []
    for key in ("keywords",):
        for value in claim_task.get(key, []) or []:
            if isinstance(value, str):
                cleaned = value.strip()
                if cleaned and cleaned.lower() not in {t.lower() for t in terms}:
                    terms.append(cleaned)

    for key in ("search_query", "claim"):
        text = claim_task.get(key, "")
        if not isinstance(text, str):
            continue
        for token in text.replace(",", " ").replace(";", " ").split():
            cleaned = token.strip().strip("\"'()[]{}").lower()
            if len(cleaned) < 3:
                continue
            if cleaned not in {t.lower() for t in terms}:
                terms.append(cleaned)
            if len(terms) >= 8:
                break
        if len(terms) >= 8:
            break

    return terms[:8]


def _escape_sparql_string(value: str) -> str:
    return value.replace("\\", "\\\\").replace('"', '\\"')


def build_nkod_query(search_terms: list[str], limit: int) -> str:
    conditions = []
    for term in search_terms:
        escaped = _escape_sparql_string(term.lower())
        term_filter = (
            f'CONTAINS(LCASE(STR(?title)), "{escaped}") || '
            f'CONTAINS(LCASE(COALESCE(STR(?description), "")), "{escaped}") || '
            f'CONTAINS(LCASE(COALESCE(STR(?keyword), "")), "{escaped}") || '
            f'CONTAINS(LCASE(COALESCE(STR(?publisher), "")), "{escaped}")'
        )
        conditions.append(f"({term_filter})")

    filter_clause = " ||\n      ".join(conditions) if conditions else "true"

    return f"""
PREFIX dcat: <http://www.w3.org/ns/dcat#>
PREFIX dct: <http://purl.org/dc/terms/>
PREFIX foaf: <http://xmlns.com/foaf/0.1/>

SELECT DISTINCT
  ?dataset
  ?title
  ?description
  ?publisher
  ?keyword
  ?landingPage
  ?distribution
  ?distributionTitle
  ?downloadURL
  ?accessURL
  ?mediaType
  ?format
  ?byteSize
WHERE {{
  ?dataset a dcat:Dataset ;
           dct:title ?title .
  FILTER(LANG(?title) = "" || LANGMATCHES(LANG(?title), "cs"))

  OPTIONAL {{
    ?dataset dct:description ?description .
    FILTER(LANG(?description) = "" || LANGMATCHES(LANG(?description), "cs"))
  }}
  OPTIONAL {{
    ?dataset dcat:keyword ?keyword .
    FILTER(LANG(?keyword) = "" || LANGMATCHES(LANG(?keyword), "cs"))
  }}
  OPTIONAL {{ ?dataset dcat:landingPage ?landingPage . }}
  OPTIONAL {{
    ?dataset dct:publisher ?publisherNode .
    OPTIONAL {{ ?publisherNode foaf:name ?publisherName . }}
    BIND(COALESCE(?publisherName, STR(?publisherNode)) AS ?publisher)
  }}
  OPTIONAL {{
    ?dataset dcat:distribution ?distribution .
    OPTIONAL {{ ?distribution dct:title ?distributionTitle . }}
    OPTIONAL {{ ?distribution dcat:downloadURL ?downloadURL . }}
    OPTIONAL {{ ?distribution dcat:accessURL ?accessURL . }}
    OPTIONAL {{ ?distribution dcat:mediaType ?mediaType . }}
    OPTIONAL {{ ?distribution dct:format ?format . }}
    OPTIONAL {{ ?distribution dcat:byteSize ?byteSize . }}
  }}

  FILTER(
      {filter_clause}
  )
}}
LIMIT {max(1, int(limit))}
""".strip()


def run_sparql_query(query: str) -> dict:
    params = urllib.parse.urlencode({"query": query})
    request = urllib.request.Request(
        f"{NKOD_SPARQL_ENDPOINT}?{params}",
        headers={
            "Accept": "application/sparql-results+json",
            "User-Agent": "nku26-summarizer/0.1",
        },
    )

    last_error: Exception | None = None
    for attempt in range(1, MAX_REQUEST_ATTEMPTS + 1):
        t0 = time.monotonic()
        try:
            with urllib.request.urlopen(
                request, timeout=DEFAULT_TIMEOUT_SECONDS
            ) as response:
                payload = response.read().decode("utf-8")
            log.info(
                "Pass4b | nkod sparql request ok | attempt=%d/%d | %.1fs | bytes=%d",
                attempt,
                MAX_REQUEST_ATTEMPTS,
                time.monotonic() - t0,
                len(payload),
            )
            return json.loads(payload)
        except (TimeoutError, URLError, json.JSONDecodeError) as exc:
            last_error = exc
            log.warning(
                "Pass4b | nkod sparql request failed | attempt=%d/%d | %.1fs | %s",
                attempt,
                MAX_REQUEST_ATTEMPTS,
                time.monotonic() - t0,
                exc,
            )
            if attempt < MAX_REQUEST_ATTEMPTS:
                time.sleep(2)

    raise RuntimeError(f"NKOD SPARQL query failed: {last_error}")


def _binding_value(binding: dict, key: str) -> str:
    value = binding.get(key)
    if not isinstance(value, dict):
        return ""
    raw = value.get("value", "")
    return raw.strip() if isinstance(raw, str) else ""


def group_candidate_bindings(bindings: list[dict]) -> list[dict]:
    grouped: dict[str, dict] = {}
    for binding in bindings:
        dataset_iri = _binding_value(binding, "dataset")
        if not dataset_iri:
            continue

        candidate = grouped.setdefault(
            dataset_iri,
            {
                "dataset_iri": dataset_iri,
                "title": _binding_value(binding, "title"),
                "description": _binding_value(binding, "description"),
                "publisher": _binding_value(binding, "publisher"),
                "landing_page": _binding_value(binding, "landingPage"),
                "keywords": [],
                "distributions": [],
                "score": 0.0,
            },
        )

        keyword = _binding_value(binding, "keyword")
        if keyword and keyword not in candidate["keywords"]:
            candidate["keywords"].append(keyword)

        distribution_iri = _binding_value(binding, "distribution")
        if distribution_iri and not any(
            d["distribution_iri"] == distribution_iri
            for d in candidate["distributions"]
        ):
            candidate["distributions"].append(
                {
                    "distribution_iri": distribution_iri,
                    "title": _binding_value(binding, "distributionTitle"),
                    "download_url": _binding_value(binding, "downloadURL"),
                    "access_url": _binding_value(binding, "accessURL"),
                    "media_type": _binding_value(binding, "mediaType"),
                    "format": _binding_value(binding, "format"),
                    "byte_size": _binding_value(binding, "byteSize"),
                }
            )

    return list(grouped.values())


def _score_candidate(
    candidate: dict, claim_task: dict, search_terms: list[str]
) -> float:
    del search_terms
    candidate_text = _candidate_text(candidate)
    title = _normalize_text(candidate.get("title", ""))
    description = _normalize_text(candidate.get("description", ""))
    publisher = _normalize_text(candidate.get("publisher", ""))
    relevance_terms = _relevance_terms(claim_task)
    score = 0.0

    for term in relevance_terms:
        if term in title:
            score += 3.0
        elif term in description:
            score += 1.5
        elif term in candidate_text:
            score += 0.75

    claim = _normalize_text(claim_task.get("claim", ""))
    search_query = _normalize_text(claim_task.get("search_query", ""))
    for phrase in (claim, search_query):
        phrase_tokens = [token for token in re.split(r"\W+", phrase) if len(token) >= 5]
        overlap = sum(1 for token in phrase_tokens if token in title)
        if overlap >= 2:
            score += overlap * 0.9

    publisher_tokens = [
        token for token in re.split(r"\W+", publisher) if len(token) >= 5
    ]
    claim_tokens = [token for token in re.split(r"\W+", claim) if len(token) >= 5]
    if publisher_tokens and any(token in claim_tokens for token in publisher_tokens):
        score += 0.75

    score += _distribution_support_score(candidate)
    score += _specific_dataset_bonus(candidate_text)
    score -= _generic_dataset_penalty(candidate_text)
    score -= _domain_mismatch_penalty(candidate_text, claim)

    if not candidate.get("distributions"):
        score -= 2.0

    return score


def search_nkod_datasets(
    claim_task: dict, base_summary_md: str, limit: int = 12
) -> list[dict]:
    query_terms = _query_terms(claim_task, base_summary_md)
    relevance_terms = _relevance_terms(claim_task)
    if not query_terms:
        return []

    query = build_nkod_query(query_terms, limit)
    log.info(
        "Pass4b | nkod search start | claim=%s | section=%s | query=%s | terms=%s | limit=%d",
        claim_task.get("claim_id", "?"),
        claim_task.get("section", ""),
        claim_task.get("search_query", ""),
        ", ".join(query_terms),
        limit,
    )
    log.info(
        "Pass4b | nkod sparql preview | claim=%s | %s",
        claim_task.get("claim_id", "?"),
        query[:1200] + ("..." if len(query) > 1200 else ""),
    )
    t0 = time.monotonic()
    response = run_sparql_query(query)
    bindings = response.get("results", {}).get("bindings", [])
    candidates = group_candidate_bindings(bindings)

    for candidate in candidates:
        candidate["claim_id"] = claim_task.get("claim_id", "")
        candidate["score"] = _score_candidate(candidate, claim_task, relevance_terms)

    candidates.sort(key=lambda item: item.get("score", 0.0), reverse=True)
    log.info(
        "Pass4b | nkod search complete | claim=%s | terms=%s | candidates=%d | %.1fs",
        claim_task.get("claim_id", "?"),
        ", ".join(query_terms),
        len(candidates),
        time.monotonic() - t0,
    )
    return candidates[:limit]
