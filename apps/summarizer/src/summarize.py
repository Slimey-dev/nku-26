"""Summarizer pipeline: extraction, synthesis, web enrichment, NKOD enrichment."""

from __future__ import annotations

import glob
import logging
import os
import re
import sys
import time
from pathlib import Path

from agent import (
    EXTRACTION_MODEL,
    EXTRACTION_PROMPT,
    SYNTHESIS_MODEL,
    SYNTHESIS_PROMPT,
    create_client,
)
from enrich import run_enrichment, run_nkod_enrichment

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [%(levelname)s] %(message)s",
    datefmt="%H:%M:%S",
    stream=sys.stderr,
)
log = logging.getLogger("summarizer")


def discover_chunks(workspace: str) -> list[str]:
    """Find all chunk markdown files in workspace, sorted by day/chunk number."""
    pattern = os.path.join(workspace, "day_*", "chunk_*.md")
    paths = sorted(glob.glob(pattern))
    if not paths:
        raise RuntimeError(f"No chunk files found in {workspace}")
    return paths


def _extract_session_number(workspace: str, chunk_paths: list[str]) -> str:
    """Try to extract the session number from the first chunk's YAML header."""
    with open(chunk_paths[0], "r", encoding="utf-8") as f:
        head = f.read(500)
    match = re.search(r"session:\s*(\d+)", head)
    return match.group(1) if match else "?"


def extract_chunk(client, chunk_path: str) -> str:
    """Pass 1: Extract a structured briefing from a single chunk using Haiku."""
    with open(chunk_path, "r", encoding="utf-8") as f:
        content = f.read()

    rel_path = "/".join(Path(chunk_path).parts[-2:])  # day_N/chunk_NNN.md
    t0 = time.monotonic()

    user_msg = f"Chunk soubor: {rel_path}\n\n{content}"
    log.info(
        "Pass1 | %s | >>> USER (%d chars):\n%s",
        rel_path,
        len(user_msg),
        user_msg[:500] + ("…" if len(user_msg) > 500 else ""),
    )

    response = client.messages.create(
        model=EXTRACTION_MODEL,
        max_tokens=4096,
        system=EXTRACTION_PROMPT,
        messages=[{"role": "user", "content": user_msg}],
    )

    dur = time.monotonic() - t0
    in_tok = response.usage.input_tokens if response.usage else 0
    out_tok = response.usage.output_tokens if response.usage else 0

    text_blocks = [b.text for b in response.content if b.type == "text"]
    assistant_text = "\n".join(text_blocks)

    log.info(
        "Pass1 | %s | in=%d out=%d tokens | %.1fs",
        rel_path,
        in_tok,
        out_tok,
        dur,
    )
    log.info(
        "Pass1 | %s | <<< ASSISTANT (%d chars):\n%s",
        rel_path,
        len(assistant_text),
        assistant_text,
    )

    return assistant_text


def synthesize_summary(client, briefings: list[str], session_number: str) -> str:
    """Pass 2: Synthesize all briefings into final summary using Sonnet."""
    prompt = SYNTHESIS_PROMPT.replace("{session_number}", session_number)

    combined = ""
    for i, briefing in enumerate(briefings, 1):
        combined += f"\n\n---\n## Briefing {i}/{len(briefings)}\n\n{briefing}"

    t0 = time.monotonic()

    user_msg = f"Zde jsou výtahy z {len(briefings)} částí jednání schůze č. {session_number}:\n{combined}"
    log.info(
        "Pass2 | synthesis | >>> USER (%d chars):\n%s",
        len(user_msg),
        user_msg[:2000] + ("…" if len(user_msg) > 2000 else ""),
    )

    response = client.messages.create(
        model=SYNTHESIS_MODEL,
        max_tokens=8192,
        system=prompt,
        messages=[{"role": "user", "content": user_msg}],
    )

    dur = time.monotonic() - t0
    in_tok = response.usage.input_tokens if response.usage else 0
    out_tok = response.usage.output_tokens if response.usage else 0

    text_blocks = [b.text for b in response.content if b.type == "text"]
    assistant_text = "\n".join(text_blocks)

    log.info(
        "Pass2 | synthesis | in=%d out=%d tokens | %.1fs",
        in_tok,
        out_tok,
        dur,
    )
    log.info(
        "Pass2 | synthesis | <<< ASSISTANT (%d chars):\n%s",
        len(assistant_text),
        assistant_text,
    )

    return assistant_text


def run_summarizer_agent(workspace: str, web_enrichment_enabled: bool = True) -> dict:
    """Run the four-pass summarizer pipeline.

    Pass 1: Extract briefings from each chunk (Haiku — cheap, parallel-ready)
    Pass 2: Synthesize all briefings into final summary (Sonnet — quality)
    Pass 3: Web-search enrichment (Sonnet + Haiku sub-agents with web search)
    Pass 4: NKOD enrichment (Sonnet + Haiku + Python dataset helpers)

    Args:
        workspace: Absolute path to workspace directory with chunk files.
        web_enrichment_enabled: Whether to run the existing web enrichment pass.

    Returns:
        Dict with 'summary' (markdown str), 'briefings' (list of dicts),
        'web_sources' (list of dicts with url/title/cited_text),
        and 'nkod_sources' (list of dataset-backed references).
    """
    client = create_client()
    t_start = time.monotonic()

    # Discover chunks
    chunk_paths = discover_chunks(workspace)
    session_number = _extract_session_number(workspace, chunk_paths)
    log.info(
        "Starting four-pass summarizer | session=%s | chunks=%d | workspace=%s",
        session_number,
        len(chunk_paths),
        workspace,
    )

    # Pass 1: Extract briefings
    log.info("=== Pass 1: Extraction (%s) ===", EXTRACTION_MODEL)
    log.info("Pass1 | SYSTEM PROMPT:\n%s", EXTRACTION_PROMPT)
    briefings_data: list[dict] = []
    for path in chunk_paths:
        rel_path = "/".join(Path(path).parts[-2:])
        briefing = extract_chunk(client, path)
        briefings_data.append({"chunk": rel_path, "content": briefing})

    # Pass 2: Synthesize
    log.info("=== Pass 2: Synthesis (%s) ===", SYNTHESIS_MODEL)
    log.info("Pass2 | SYSTEM PROMPT:\n%s", SYNTHESIS_PROMPT)
    briefing_texts = [b["content"] for b in briefings_data]
    summary_md = synthesize_summary(client, briefing_texts, session_number)

    # Pass 3: Web enrichment
    if web_enrichment_enabled:
        log.info("=== Pass 3: Web Enrichment ===")
        enriched_md, web_sources = run_enrichment(client, summary_md)
    else:
        log.info("=== Pass 3: Web Enrichment Skipped ===")
        enriched_md, web_sources = summary_md, []

    # Pass 4: NKOD enrichment
    log.info("=== Pass 4: NKOD Enrichment ===")
    final_md, nkod_sources = run_nkod_enrichment(
        client,
        base_summary_md=summary_md,
        web_enriched_md=enriched_md,
        workspace=workspace,
    )

    elapsed = time.monotonic() - t_start
    log.info(
        "Pipeline finished | chunks=%d | web_sources=%d | nkod_sources=%d | %.0fs elapsed",
        len(chunk_paths),
        len(web_sources),
        len(nkod_sources),
        elapsed,
    )

    # Write summary.md to workspace (web + NKOD enriched version)
    summary_path = os.path.join(workspace, "summary.md")
    with open(summary_path, "w", encoding="utf-8") as f:
        f.write(final_md)

    return {
        "summary": final_md,
        "briefings": briefings_data,
        "web_sources": web_sources,
        "nkod_sources": nkod_sources,
    }
