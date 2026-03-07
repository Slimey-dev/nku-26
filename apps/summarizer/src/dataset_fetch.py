from __future__ import annotations

import hashlib
import logging
import os
import ssl
import time
import urllib.parse
import urllib.request
from urllib.error import URLError

import certifi

log = logging.getLogger("summarizer")

MAX_DOWNLOAD_BYTES = 50 * 1024 * 1024
DOWNLOAD_TIMEOUT_SECONDS = 90
MAX_DOWNLOAD_ATTEMPTS = 2
SUPPORTED_FORMAT_HINTS = ("csv", "json", "jsonl", "xml", "txt", "text", "tsv")
BLOCKED_EXTENSIONS = (".xlsx", ".xls", ".ods", ".zip", ".pdf", ".doc", ".docx")
# Row-based formats can be safely truncated mid-download.
_TRUNCABLE_EXTENSIONS = (".csv", ".tsv", ".jsonl", ".txt")


def artifact_dir_for_dataset(workspace: str, dataset_iri: str) -> str:
    dataset_hash = hashlib.sha1(dataset_iri.encode("utf-8")).hexdigest()[:12]
    path = os.path.join(workspace, "nkod", f"dataset_{dataset_hash}")
    os.makedirs(path, exist_ok=True)
    return path


def _looks_supported(media_type: str, fmt: str, url: str) -> bool:
    path = urllib.parse.urlparse(url).path.lower()
    if any(path.endswith(ext) for ext in BLOCKED_EXTENSIONS):
        return False

    if any(
        path.endswith(ext)
        for ext in (".csv", ".json", ".jsonl", ".xml", ".txt", ".tsv")
    ):
        return True

    media = media_type.lower()
    fmt_lower = fmt.lower()
    combined = " ".join([media, fmt_lower])

    exact_hints = (
        "text/csv",
        "application/csv",
        "application/json",
        "application/ld+json",
        "application/xml",
        "text/xml",
        "text/plain",
        "text/tab-separated-values",
        "/csv",
        "/json",
        "/jsonl",
        "/xml",
        "/txt",
        "/tsv",
    )
    return any(hint in combined for hint in exact_hints)


def choose_distribution(candidate: dict) -> dict | None:
    best: dict | None = None
    best_score = -1.0
    for distribution in candidate.get("distributions", []):
        url = distribution.get("download_url") or distribution.get("access_url") or ""
        if not url:
            continue
        media_type = distribution.get("media_type", "")
        fmt = distribution.get("format", "")
        if not _looks_supported(media_type, fmt, url):
            continue

        score = 0.0
        if distribution.get("download_url"):
            score += 2.0
        if "csv" in (media_type + fmt).lower():
            score += 1.0
        if any(
            token in (media_type + fmt).lower()
            for token in ("json", "xml", "text", "tsv")
        ):
            score += 0.5
        if best is None or score > best_score:
            best = distribution
            best_score = score
    return best


def _guess_extension(url: str, media_type: str, fmt: str) -> str:
    path = urllib.parse.urlparse(url).path.lower()
    for ext in (".csv", ".json", ".jsonl", ".xml", ".txt", ".tsv"):
        if path.endswith(ext):
            return ext
    combined = f"{media_type} {fmt}".lower()
    if "csv" in combined:
        return ".csv"
    if "jsonl" in combined:
        return ".jsonl"
    if "json" in combined:
        return ".json"
    if "xml" in combined:
        return ".xml"
    if "tsv" in combined:
        return ".tsv"
    return ".txt"


def _make_ssl_contexts() -> list[ssl.SSLContext]:
    """Return SSL contexts to try in order: verified (certifi), then unverified fallback."""
    verified = ssl.create_default_context(cafile=certifi.where())
    unverified = ssl.create_default_context()
    unverified.check_hostname = False
    unverified.verify_mode = ssl.CERT_NONE
    return [verified, unverified]


def _download_body(
    url: str, ssl_ctx: ssl.SSLContext, truncable: bool
) -> bytes | None:
    """Download body bytes, returning None if oversize and not truncable."""
    request = urllib.request.Request(
        url, headers={"User-Agent": "nku26-summarizer/0.1"}
    )
    with urllib.request.urlopen(
        request, timeout=DOWNLOAD_TIMEOUT_SECONDS, context=ssl_ctx
    ) as response:
        content_length = response.headers.get("Content-Length")
        if content_length:
            try:
                if int(content_length) > MAX_DOWNLOAD_BYTES and not truncable:
                    log.warning(
                        "Pass4d | skip oversized distribution | url=%s bytes=%s",
                        url,
                        content_length,
                    )
                    return None
            except ValueError:
                pass

        body = response.read(MAX_DOWNLOAD_BYTES + 1)
        truncated = len(body) > MAX_DOWNLOAD_BYTES
        if truncated and not truncable:
            log.warning(
                "Pass4d | skip oversized downloaded payload | url=%s", url
            )
            return None
        if truncated:
            body = body[:MAX_DOWNLOAD_BYTES]
            last_nl = body.rfind(b"\n")
            if last_nl > 0:
                body = body[: last_nl + 1]
            log.info(
                "Pass4d | truncated large file to %d bytes | url=%s",
                len(body), url,
            )
        return body


def download_distribution(choice: dict, workspace: str) -> dict | None:
    url = choice.get("download_url") or choice.get("access_url") or ""
    if not url:
        return None

    ext = _guess_extension(
        url, choice.get("media_type", ""), choice.get("format", "")
    )
    truncable = ext.lower() in _TRUNCABLE_EXTENSIONS
    ssl_contexts = _make_ssl_contexts()
    last_error: Exception | None = None
    artifact_path = ""

    for attempt in range(1, MAX_DOWNLOAD_ATTEMPTS + 1):
        for ctx_idx, ssl_ctx in enumerate(ssl_contexts):
            try:
                body = _download_body(url, ssl_ctx, truncable)
                if body is None:
                    return None  # oversize — don't retry

                if ctx_idx > 0:
                    log.warning(
                        "Pass4d | SSL fallback (unverified) used | url=%s", url
                    )

                artifact_dir = artifact_dir_for_dataset(
                    workspace, choice.get("dataset_iri", url)
                )
                artifact_path = os.path.join(artifact_dir, f"raw{ext}")
                with open(artifact_path, "wb") as f:
                    f.write(body)

                return {
                    "dataset_iri": choice.get("dataset_iri", ""),
                    "dataset_title": choice.get("dataset_title", ""),
                    "publisher": choice.get("publisher", ""),
                    "landing_page": choice.get("landing_page", ""),
                    "distribution_iri": choice.get("distribution_iri", ""),
                    "distribution_url": url,
                    "media_type": choice.get("media_type", ""),
                    "format": choice.get("format", ""),
                    "artifact_path": artifact_path,
                }
            except (TimeoutError, URLError) as exc:
                last_error = exc
                if "SSL" in str(exc) and ctx_idx < len(ssl_contexts) - 1:
                    continue  # try next SSL context
                log.warning(
                    "Pass4d | dataset download failed | attempt=%d/%d | url=%s | %s",
                    attempt,
                    MAX_DOWNLOAD_ATTEMPTS,
                    url,
                    exc,
                )
                break  # move to next attempt
        if attempt < MAX_DOWNLOAD_ATTEMPTS:
            time.sleep(2)

    log.warning(
        "Pass4d | giving up on dataset download | url=%s | %s", url, last_error
    )
    return None
