"""CLI entrypoint for the summarizer service."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from summarize import run_summarizer_agent


def main() -> None:
    parser = argparse.ArgumentParser(
        description="NKU26 Parliamentary Session Summarizer"
    )
    parser.add_argument(
        "--input", required=True, help="Input directory containing input.json"
    )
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
        if job_type == "summarize_session":
            result = run_summarizer_agent(
                workspace,
                web_enrichment_enabled=config.get("web_enrichment_enabled", True),
            )
            # Write summary.md to output (enriched with web context and NKOD context)
            (output_dir / "summary.md").write_text(result["summary"], encoding="utf-8")
            # Write briefings.json (Haiku extraction outputs) to output
            _write_json(output_dir / "briefings.json", result["briefings"])
            # Write web_sources.json (web research results) to output
            _write_json(output_dir / "web_sources.json", result.get("web_sources", []))
            # Write nkod_sources.json (NKOD dataset-backed references) to output
            _write_json(
                output_dir / "nkod_sources.json", result.get("nkod_sources", [])
            )
            report["model"] = "haiku-4.5+sonnet-4.6+web+nkod-enriched"
        elif job_type == "web_enrich":
            from enrich import run_enrichment
            from agent import create_client

            summary_markdown = config.get("summary_markdown", "")
            if not summary_markdown:
                raise ValueError("summary_markdown is required for web_enrich")
            client = create_client()

            enriched_md, web_sources = run_enrichment(client, summary_markdown)

            (output_dir / "summary.md").write_text(enriched_md, encoding="utf-8")
            _write_json(output_dir / "web_sources.json", web_sources)
            report["model"] = "sonnet-4.6+haiku-4.5+web-enriched"

        elif job_type == "nkod_enrich":
            from enrich import run_nkod_enrichment
            from agent import create_client

            summary_markdown = config.get("summary_markdown", "")
            if not summary_markdown:
                raise ValueError("summary_markdown is required for nkod_enrich")
            client = create_client()
            workspace = config.get("workspace", "") or str(Path(args.input))

            final_md, nkod_sources = run_nkod_enrichment(
                client,
                base_summary_md=summary_markdown,
                web_enriched_md=summary_markdown,
                workspace=workspace,
            )

            (output_dir / "summary.md").write_text(final_md, encoding="utf-8")
            _write_json(output_dir / "nkod_sources.json", nkod_sources)
            report["model"] = "sonnet-4.6+haiku-4.5+nkod-enriched"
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


def _write_json(path: Path, data: object) -> None:
    with open(path, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2)


if __name__ == "__main__":
    main()
