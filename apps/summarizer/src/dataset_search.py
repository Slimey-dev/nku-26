from __future__ import annotations

import json
import re

DEFAULT_MATCH_LIMIT = 10
MAX_MATCH_LIMIT = 20
MAX_MATCH_TEXT_LENGTH = 2000


def load_prepared_records(prepared_path: str) -> dict:
    with open(prepared_path, "r", encoding="utf-8") as f:
        payload = json.load(f)
    if not isinstance(payload, dict):
        raise ValueError("Prepared artifact must be a JSON object")
    return payload


def _normalize_text(value: str) -> str:
    return re.sub(r"\s+", " ", value.lower()).strip()


def _compact_numeric(value: str) -> str:
    return re.sub(r"[^\d]", "", value)


def _tokenize_query(query: str) -> list[str]:
    tokens = []
    for token in re.split(r"\s+", query):
        cleaned = token.strip().lower()
        if cleaned:
            tokens.append(cleaned)
    return tokens


def _limit_value(limit: int | None) -> int:
    if limit is None:
        return DEFAULT_MATCH_LIMIT
    return max(1, min(int(limit), MAX_MATCH_LIMIT))


def _fields_subset(fields: dict, field_names: list[str] | None) -> dict:
    if not field_names:
        return fields
    wanted = {field.lower() for field in field_names}
    return {key: value for key, value in fields.items() if key.lower() in wanted}


def _contains_score(record_text: str, query: str) -> float:
    lowered = _normalize_text(record_text)
    tokens = _tokenize_query(query)
    if not tokens:
        return 0.0
    score = 0.0
    if _normalize_text(query) in lowered:
        score += 2.0
    for token in tokens:
        if token in lowered:
            score += 1.0
    if sum(1 for token in tokens if token in lowered) >= 2:
        score += 1.0
    return score


def _numeric_score(record_text: str, query: str) -> float:
    compact_text = _compact_numeric(record_text)
    compact_query = _compact_numeric(query)
    if not compact_query:
        return 0.0
    if compact_query in compact_text:
        return 5.0
    return 0.0


def _regex_score(record_text: str, query: str) -> float:
    try:
        if re.search(query, record_text, flags=re.IGNORECASE):
            return 3.0
    except re.error:
        return 0.0
    return 0.0


def _field_score(fields: dict, query: str, field_names: list[str] | None) -> float:
    relevant_fields = _fields_subset(fields, field_names)
    if not relevant_fields:
        return 0.0
    score = 0.0
    normalized_query = _normalize_text(query)
    query_tokens = _tokenize_query(query)
    for key, value in relevant_fields.items():
        combined = _normalize_text(f"{key} {value}")
        if normalized_query and normalized_query in combined:
            score += 2.0
        for token in query_tokens:
            if token in combined:
                score += 1.0
    return score


def search_prepared_records(
    prepared_path: str,
    query: str,
    mode: str = "contains",
    field_names: list[str] | None = None,
    limit: int = DEFAULT_MATCH_LIMIT,
) -> dict:
    payload = load_prepared_records(prepared_path)
    records = payload.get("records", [])
    bounded_limit = _limit_value(limit)

    matches = []
    for record in records:
        record_text = str(record.get("record_text", ""))
        fields = record.get("fields", {}) or {}

        score = 0.0
        if mode == "numeric":
            score = _numeric_score(record_text, query)
        elif mode == "regex":
            score = _regex_score(record_text, query)
        elif mode == "field":
            score = _field_score(fields, query, field_names)
        else:
            score = _contains_score(record_text, query)

        if score <= 0:
            continue

        matches.append(
            {
                "locator": record.get("locator", {}),
                "matched_text": record_text[:MAX_MATCH_TEXT_LENGTH],
                "matched_fields": _fields_subset(fields, field_names),
                "score": score + float(record.get("score", 0.0)) * 0.1,
            }
        )

    matches.sort(key=lambda item: item["score"], reverse=True)
    limited = matches[:bounded_limit]
    return {
        "matches": limited,
        "truncated": len(matches) > bounded_limit,
        "total_matches": len(matches),
    }
