from __future__ import annotations

import json
import logging
import time
import urllib.parse
import urllib.request
from urllib.error import URLError

log = logging.getLogger("summarizer")

NKOD_SPARQL_ENDPOINT = "https://data.gov.cz/sparql"
DEFAULT_TIMEOUT_SECONDS = 60
MAX_REQUEST_ATTEMPTS = 2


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
                "nkod sparql ok | attempt=%d/%d | %.1fs | bytes=%d",
                attempt,
                MAX_REQUEST_ATTEMPTS,
                time.monotonic() - t0,
                len(payload),
            )
            return json.loads(payload)
        except (TimeoutError, URLError, json.JSONDecodeError) as exc:
            last_error = exc
            log.warning(
                "nkod sparql failed | attempt=%d/%d | %.1fs | %s",
                attempt,
                MAX_REQUEST_ATTEMPTS,
                time.monotonic() - t0,
                exc,
            )
            if attempt < MAX_REQUEST_ATTEMPTS:
                time.sleep(2)

    raise RuntimeError(f"NKOD SPARQL query failed: {last_error}")


def simplify_bindings(bindings: list[dict]) -> list[dict]:
    """Convert SPARQL JSON bindings to simple key-value dicts."""
    results = []
    for binding in bindings:
        row = {}
        for key, val in binding.items():
            if isinstance(val, dict):
                row[key] = val.get("value", "")
            else:
                row[key] = str(val) if val else ""
        results.append(row)
    return results


def fetch_dataset_distributions(dataset_iri: str) -> list[dict]:
    """Fetch distributions for a single dataset IRI."""
    query = f"""
PREFIX dcat: <http://www.w3.org/ns/dcat#>
PREFIX dct: <http://purl.org/dc/terms/>

SELECT ?distribution ?title ?downloadURL ?accessURL ?mediaType ?format ?byteSize
WHERE {{
  <{dataset_iri}> dcat:distribution ?distribution .
  OPTIONAL {{ ?distribution dct:title ?title . }}
  OPTIONAL {{ ?distribution dcat:downloadURL ?downloadURL . }}
  OPTIONAL {{ ?distribution dcat:accessURL ?accessURL . }}
  OPTIONAL {{ ?distribution dcat:mediaType ?mediaType . }}
  OPTIONAL {{ ?distribution dct:format ?format . }}
  OPTIONAL {{ ?distribution dcat:byteSize ?byteSize . }}
}}
""".strip()

    response = run_sparql_query(query)
    bindings = response.get("results", {}).get("bindings", [])

    distributions: list[dict] = []
    seen: set[str] = set()
    for binding in bindings:
        iri = binding.get("distribution", {}).get("value", "")
        if not iri or iri in seen:
            continue
        seen.add(iri)
        distributions.append({
            "distribution_iri": iri,
            "title": binding.get("title", {}).get("value", ""),
            "download_url": binding.get("downloadURL", {}).get("value", ""),
            "access_url": binding.get("accessURL", {}).get("value", ""),
            "media_type": binding.get("mediaType", {}).get("value", ""),
            "format": binding.get("format", {}).get("value", ""),
            "byte_size": binding.get("byteSize", {}).get("value", ""),
        })

    return distributions
