"""CLI entrypoint for the summarizer service."""

from __future__ import annotations

import argparse
import json
import os
import sys
from pathlib import Path

from summarize import summarize_chunk, merge_day_summaries, merge_session_summaries


def main() -> None:
    parser = argparse.ArgumentParser(description="NKU26 Parliamentary Session Summarizer")
    parser.add_argument("--input", required=True, help="Input directory containing input.json")
    parser.add_argument("--output", required=True, help="Output directory for results")
    args = parser.parse_args()

    input_path = Path(args.input) / "input.json"
    if not input_path.exists():
        print(f"Error: {input_path} not found", file=sys.stderr)
        sys.exit(1)

    with open(input_path, "r", encoding="utf-8") as f:
        config = json.load(f)

    job_type = config.get("job_type", "")
    workspace = config.get("workspace", "")
    output_dir = Path(args.output)
    output_dir.mkdir(parents=True, exist_ok=True)

    report = {"status": "completed", "job_type": job_type}

    try:
        if job_type == "summary_chunk":
            chunk_file = config["chunk_file"]
            result = summarize_chunk(workspace, chunk_file)
            result["model"] = result.get("model", "claude-sonnet-4-20250514")
            _write_json(output_dir / "chunk_summary.json", result)

        elif job_type == "summary_day_merge":
            day_dir = config["day_dir"]
            chunk_summaries = config["chunk_summaries"]
            result = merge_day_summaries(workspace, day_dir, chunk_summaries)
            result["model"] = result.get("model", "claude-sonnet-4-20250514")
            _write_json(output_dir / "day_summary.json", result)

        elif job_type == "summary_session_merge":
            day_summaries = config["day_summaries"]
            result = merge_session_summaries(workspace, day_summaries)
            result["model"] = result.get("model", "claude-sonnet-4-20250514")
            _write_json(output_dir / "session_summary.json", result)

        else:
            report["status"] = "failed"
            report["error"] = f"Unknown job_type: {job_type}"

    except Exception as e:
        report["status"] = "failed"
        report["error"] = str(e)

    _write_json(output_dir / "report.json", report)

    if report["status"] == "failed":
        print(f"Error: {report.get('error', 'unknown')}", file=sys.stderr)
        sys.exit(1)


def _write_json(path: Path, data: dict) -> None:
    with open(path, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2)


if __name__ == "__main__":
    main()
