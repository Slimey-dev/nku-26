from __future__ import annotations

import json
import logging
import urllib.parse
import urllib.request

log = logging.getLogger("summarizer")

NKOD_SPARQL_ENDPOINT = "https://data.gov.cz/sparql"
DEFAULT_TIMEOUT_SECONDS = 20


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
    with urllib.request.urlopen(request, timeout=DEFAULT_TIMEOUT_SECONDS) as response:
        payload = response.read().decode("utf-8")
    return json.loads(payload)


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


def _score_candidate(candidate: dict, search_terms: list[str]) -> float:
    haystack = " ".join(
        [
            candidate.get("title", ""),
            candidate.get("description", ""),
            candidate.get("publisher", ""),
            " ".join(candidate.get("keywords", [])),
        ]
    ).lower()
    score = 0.0
    for term in search_terms:
        if term.lower() in haystack:
            score += 1.0
    for distribution in candidate.get("distributions", []):
        media_type = (distribution.get("media_type") or "").lower()
        fmt = (distribution.get("format") or "").lower()
        if any(
            token in media_type or token in fmt
            for token in ("csv", "json", "xml", "text", "tsv")
        ):
            score += 0.25
            break
    return score


def search_nkod_datasets(
    claim_task: dict, base_summary_md: str, limit: int = 12
) -> list[dict]:
    search_terms = build_search_terms(claim_task, base_summary_md)
    if not search_terms:
        return []

    query = build_nkod_query(search_terms, limit)
    response = run_sparql_query(query)
    bindings = response.get("results", {}).get("bindings", [])
    candidates = group_candidate_bindings(bindings)

    for candidate in candidates:
        candidate["claim_id"] = claim_task.get("claim_id", "")
        candidate["score"] = _score_candidate(candidate, search_terms)

    candidates.sort(key=lambda item: item.get("score", 0.0), reverse=True)
    log.info(
        "Pass4b | nkod search | claim=%s | terms=%s | candidates=%d",
        claim_task.get("claim_id", "?"),
        ", ".join(search_terms),
        len(candidates),
    )
    return candidates[:limit]
