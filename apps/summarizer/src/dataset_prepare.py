from __future__ import annotations

import csv
import json
import os
import re
from io import StringIO
from xml.etree import ElementTree

MAX_PREVIEW_RECORDS = 25


def _read_text_with_fallback(path: str) -> str:
    with open(path, "rb") as f:
        raw = f.read()
    for encoding in ("utf-8-sig", "utf-16", "cp1250", "latin-1"):
        try:
            return raw.decode(encoding)
        except UnicodeDecodeError:
            continue
    return raw.decode("utf-8", errors="replace")


def _selection_terms(selection: dict) -> list[str]:
    terms: list[str] = []
    for key in ("keywords", "expected_fields"):
        for value in selection.get(key, []) or []:
            if isinstance(value, str) and value.strip():
                terms.append(value.strip().lower())
    for key in ("claim", "search_query"):
        text = selection.get(key, "")
        if isinstance(text, str):
            for token in text.lower().split():
                if len(token) >= 4:
                    terms.append(token.strip("\"'()[]{}.,:;"))
    seen = set()
    ordered = []
    for term in terms:
        if term and term not in seen:
            seen.add(term)
            ordered.append(term)
    return ordered[:12]


def _numeric_terms(selection: dict) -> list[str]:
    values: list[str] = []
    for key in ("claim", "search_query"):
        text = selection.get(key, "")
        if isinstance(text, str):
            values.extend(re.findall(r"\d+[\d\s.,]*", text))
    normalized = []
    seen = set()
    for value in values:
        compact = re.sub(r"\s+", "", value.strip())
        if compact and compact not in seen:
            seen.add(compact)
            normalized.append(compact)
    return normalized[:8]


def _expected_fields(selection: dict) -> list[str]:
    fields = []
    for value in selection.get("expected_fields", []) or []:
        if isinstance(value, str) and value.strip():
            fields.append(value.strip().lower())
    return fields[:12]


def _score_text(
    text: str, terms: list[str], numbers: list[str], expected_fields: list[str]
) -> float:
    lowered = text.lower()
    compact = re.sub(r"\s+", "", lowered)
    score = 0.0

    for term in terms:
        if term in lowered:
            score += 1.0

    for number in numbers:
        if number.lower() in compact:
            score += 3.0

    for field in expected_fields:
        if field in lowered:
            score += 1.5

    if sum(1 for term in terms if term in lowered) >= 2:
        score += 1.0

    return score


def _prepared_path(artifact_path: str) -> str:
    return os.path.join(os.path.dirname(artifact_path), "prepared.json")


def prepare_csv_artifact(path: str, selection: dict) -> dict:
    rows = []
    terms = _selection_terms(selection)
    numbers = _numeric_terms(selection)
    expected_fields = _expected_fields(selection)
    text_data = _read_text_with_fallback(path)
    delimiter = "\t" if path.lower().endswith(".tsv") else ","
    reader = csv.DictReader(StringIO(text_data), delimiter=delimiter)
    for idx, row in enumerate(reader, 1):
        text = "; ".join(f"{k}={v}" for k, v in row.items())
        rows.append(
            {
                "score": _score_text(text, terms, numbers, expected_fields),
                "record_locator": {"type": "csv_row", "row": idx},
                "record_text": text[:2000],
            }
        )
    rows.sort(key=lambda item: item["score"], reverse=True)
    preview = rows[:MAX_PREVIEW_RECORDS]
    return {"prepared_path": _prepared_path(path), "preview": preview}


def _iter_json_records(payload):
    if isinstance(payload, list):
        for idx, item in enumerate(payload):
            yield f"$[{idx}]", item
        return
    if isinstance(payload, dict):
        for key in ("items", "data", "results", "records"):
            value = payload.get(key)
            if isinstance(value, list):
                for idx, item in enumerate(value):
                    yield f"$.{key}[{idx}]", item
                return
        yield "$", payload


def prepare_json_artifact(path: str, selection: dict) -> dict:
    terms = _selection_terms(selection)
    numbers = _numeric_terms(selection)
    expected_fields = _expected_fields(selection)
    if path.lower().endswith(".jsonl"):
        with open(path, "r", encoding="utf-8") as f:
            payload = [json.loads(line) for line in f if line.strip()][:200]
    else:
        with open(path, "r", encoding="utf-8") as f:
            payload = json.load(f)

    rows = []
    for locator, item in _iter_json_records(payload):
        text = json.dumps(item, ensure_ascii=False, sort_keys=True)
        rows.append(
            {
                "score": _score_text(text, terms, numbers, expected_fields),
                "record_locator": {"type": "json_path", "path": locator},
                "record_text": text[:2000],
            }
        )
    rows.sort(key=lambda item: item["score"], reverse=True)
    preview = rows[:MAX_PREVIEW_RECORDS]
    return {"prepared_path": _prepared_path(path), "preview": preview}


def prepare_xml_artifact(path: str, selection: dict) -> dict:
    terms = _selection_terms(selection)
    numbers = _numeric_terms(selection)
    expected_fields = _expected_fields(selection)
    tree = ElementTree.parse(path)
    root = tree.getroot()

    rows = []
    for idx, child in enumerate(list(root)[:200], 1):
        text = ElementTree.tostring(child, encoding="unicode")
        rows.append(
            {
                "score": _score_text(text, terms, numbers, expected_fields),
                "record_locator": {"type": "xml_item", "index": idx, "tag": child.tag},
                "record_text": text[:2000],
            }
        )
    rows.sort(key=lambda item: item["score"], reverse=True)
    preview = rows[:MAX_PREVIEW_RECORDS]
    return {"prepared_path": _prepared_path(path), "preview": preview}


def prepare_text_artifact(path: str, selection: dict) -> dict:
    terms = _selection_terms(selection)
    numbers = _numeric_terms(selection)
    expected_fields = _expected_fields(selection)
    rows = []
    for idx, line in enumerate(_read_text_with_fallback(path).splitlines(), 1):
        rows.append(
            {
                "score": _score_text(line, terms, numbers, expected_fields),
                "record_locator": {"type": "text_line", "line": idx},
                "record_text": line.strip()[:2000],
            }
        )
    rows.sort(key=lambda item: item["score"], reverse=True)
    preview = rows[:MAX_PREVIEW_RECORDS]
    return {"prepared_path": _prepared_path(path), "preview": preview}


def prepare_artifact_for_claim(artifact: dict, selection: dict) -> dict | None:
    path = artifact.get("artifact_path", "")
    lower = path.lower()
    if lower.endswith(".csv") or lower.endswith(".tsv"):
        prepared = prepare_csv_artifact(path, selection)
    elif lower.endswith(".json") or lower.endswith(".jsonl"):
        prepared = prepare_json_artifact(path, selection)
    elif lower.endswith(".xml"):
        prepared = prepare_xml_artifact(path, selection)
    else:
        prepared = prepare_text_artifact(path, selection)

    payload = {
        "claim_id": selection.get("claim_id", ""),
        "section": selection.get("section", ""),
        "claim": selection.get("claim", ""),
        "search_query": selection.get("search_query", ""),
        "keywords": selection.get("keywords", []),
        "dataset_iri": artifact.get("dataset_iri", ""),
        "dataset_title": artifact.get("dataset_title", ""),
        "publisher": artifact.get("publisher", ""),
        "landing_page": artifact.get("landing_page", ""),
        "distribution_url": artifact.get("distribution_url", ""),
        "media_type": artifact.get("media_type", ""),
        "artifact_path": artifact.get("artifact_path", ""),
        "prepared_path": prepared["prepared_path"],
        "preview": prepared["preview"],
    }

    with open(prepared["prepared_path"], "w", encoding="utf-8") as f:
        json.dump(payload, f, ensure_ascii=False, indent=2)

    return payload
