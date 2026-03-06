"""Summarization agent using Claude with compaction and text editor tool."""

from __future__ import annotations

import logging
import os
import subprocess
import sys
import time
from pathlib import Path

import anthropic

from agent import (
    COMPACTION_BETA,
    COMPACTION_INSTRUCTIONS,
    COMPACTION_TRIGGER_TOKENS,
    MAX_COMPACTIONS,
    MAX_TURNS,
    MODEL,
    SYSTEM_PROMPT,
    create_client,
)

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [%(levelname)s] %(message)s",
    datefmt="%H:%M:%S",
    stream=sys.stderr,
)
log = logging.getLogger("summarizer")

# Custom tools for reading workspace files (read-only).
# Claude also gets the built-in text_editor_20250728 for writing summary.md.
CUSTOM_TOOLS: list[dict] = [
    {
        "name": "read_file",
        "description": "Read the contents of a file. Returns the full file or a range of lines.",
        "input_schema": {
            "type": "object",
            "properties": {
                "path": {
                    "type": "string",
                    "description": "Path to the file relative to the workspace root.",
                },
                "start_line": {
                    "type": "integer",
                    "description": "1-based start line (optional, reads from beginning if omitted).",
                },
                "end_line": {
                    "type": "integer",
                    "description": "1-based end line (optional, reads to end if omitted).",
                },
            },
            "required": ["path"],
        },
    },
    {
        "name": "grep",
        "description": "Search for a pattern in files. Returns matching lines with file paths and line numbers.",
        "input_schema": {
            "type": "object",
            "properties": {
                "pattern": {
                    "type": "string",
                    "description": "The regex pattern to search for.",
                },
                "path": {
                    "type": "string",
                    "description": "File or directory path relative to workspace root. Defaults to '.' (whole workspace).",
                },
            },
            "required": ["pattern"],
        },
    },
    {
        "name": "list_files",
        "description": "List files and directories at the given path.",
        "input_schema": {
            "type": "object",
            "properties": {
                "path": {
                    "type": "string",
                    "description": "Directory path relative to workspace root. Defaults to '.'.",
                },
            },
        },
    },
]


def _resolve_path(workspace: str, relative: str) -> str:
    """Resolve a relative path within the workspace, preventing path traversal."""
    base = Path(workspace).resolve()
    target = (base / relative).resolve()
    if not str(target).startswith(str(base)):
        raise ValueError(f"Path traversal attempt: {relative}")
    return str(target)


def _handle_custom_tool(workspace: str, tool_name: str, tool_input: dict) -> str:
    """Execute a custom tool call and return the result as a string."""
    if tool_name == "read_file":
        file_path = _resolve_path(workspace, tool_input["path"])
        if not os.path.isfile(file_path):
            return f"Error: File not found: {tool_input['path']}"
        with open(file_path, "r", encoding="utf-8") as f:
            lines = f.readlines()
        start = tool_input.get("start_line", 1) - 1
        end = tool_input.get("end_line", len(lines))
        start = max(0, start)
        end = min(len(lines), end)
        selected = lines[start:end]
        numbered = []
        for i, line in enumerate(selected, start=start + 1):
            numbered.append(f"{i:>5}| {line.rstrip()}")
        return "\n".join(numbered)

    elif tool_name == "grep":
        pattern = tool_input["pattern"]
        search_path = _resolve_path(workspace, tool_input.get("path", "."))
        try:
            result = subprocess.run(
                ["grep", "-rn", "--include=*.md", "-E", pattern, search_path],
                capture_output=True,
                text=True,
                timeout=30,
            )
            output = result.stdout.strip()
            if not output:
                return "No matches found."
            base = str(Path(workspace).resolve())
            output = output.replace(base + "/", "")
            lines = output.split("\n")
            if len(lines) > 100:
                return "\n".join(lines[:100]) + f"\n... ({len(lines) - 100} more matches)"
            return output
        except subprocess.TimeoutExpired:
            return "Error: Search timed out."

    elif tool_name == "list_files":
        dir_path = _resolve_path(workspace, tool_input.get("path", "."))
        if not os.path.isdir(dir_path):
            return f"Error: Directory not found: {tool_input.get('path', '.')}"
        entries = sorted(os.listdir(dir_path))
        result_lines = []
        for entry in entries:
            full = os.path.join(dir_path, entry)
            suffix = "/" if os.path.isdir(full) else ""
            result_lines.append(f"{entry}{suffix}")
        return "\n".join(result_lines) if result_lines else "(empty directory)"

    return f"Error: Unknown tool: {tool_name}"


def _handle_text_editor(workspace: str, tool_input: dict) -> str:
    """Handle the text_editor_20250728 tool calls — file operations on summary.md."""
    command = tool_input.get("command", "")
    path = tool_input.get("path", "")

    # All paths are relative to workspace
    abs_path = _resolve_path(workspace, path) if path else ""

    if command == "view":
        if not path:
            return "Error: path is required"
        if os.path.isdir(abs_path):
            entries = sorted(os.listdir(abs_path))
            return "\n".join(
                f"{e}/" if os.path.isdir(os.path.join(abs_path, e)) else e
                for e in entries
            ) or "(empty directory)"
        if not os.path.isfile(abs_path):
            return f"Error: File not found: {path}"
        with open(abs_path, "r", encoding="utf-8") as f:
            lines = f.readlines()
        view_range = tool_input.get("view_range")
        if view_range:
            start, end = view_range
            start = max(1, start)
            end = len(lines) if end == -1 else min(len(lines), end)
            lines = lines[start - 1 : end]
            offset = start
        else:
            offset = 1
        numbered = []
        for i, line in enumerate(lines, start=offset):
            numbered.append(f"{i:>5}\t{line.rstrip()}")
        return "\n".join(numbered)

    elif command == "create":
        file_text = tool_input.get("file_text", "")
        os.makedirs(os.path.dirname(abs_path), exist_ok=True)
        with open(abs_path, "w", encoding="utf-8") as f:
            f.write(file_text)
        return f"File created: {path}"

    elif command == "str_replace":
        old_str = tool_input.get("old_str", "")
        new_str = tool_input.get("new_str", "")
        if not os.path.isfile(abs_path):
            return f"Error: File not found: {path}"
        with open(abs_path, "r", encoding="utf-8") as f:
            content = f.read()
        count = content.count(old_str)
        if count == 0:
            return f"Error: old_str not found in {path}"
        if count > 1:
            return f"Error: old_str found {count} times in {path}, must be unique"
        content = content.replace(old_str, new_str, 1)
        with open(abs_path, "w", encoding="utf-8") as f:
            f.write(content)
        return "Successfully replaced text at exactly one location."

    elif command == "insert":
        insert_line = tool_input.get("insert_line", 0)
        insert_text = tool_input.get("insert_text", "")
        if not os.path.isfile(abs_path):
            return f"Error: File not found: {path}"
        with open(abs_path, "r", encoding="utf-8") as f:
            lines = f.readlines()
        insert_line = max(0, min(insert_line, len(lines)))
        new_lines = insert_text.split("\n")
        for idx, nl in enumerate(new_lines):
            lines.insert(insert_line + idx, nl + "\n")
        with open(abs_path, "w", encoding="utf-8") as f:
            f.writelines(lines)
        return f"Inserted {len(new_lines)} lines after line {insert_line}."

    return f"Error: Unknown command: {command}"


def run_summarizer_agent(workspace: str) -> str:
    """Run the summarizer agent loop with compaction.

    The agent reads chunk files from workspace, builds summary.md incrementally
    using the text editor tool, and uses compaction to manage context.

    Args:
        workspace: Absolute path to workspace directory with chunk files.

    Returns:
        Content of the final summary.md file.
    """
    client = create_client()

    system = [
        {
            "type": "text",
            "text": SYSTEM_PROMPT,
            "cache_control": {"type": "ephemeral"},
        }
    ]

    # Tools: text_editor (built-in, Anthropic-defined) + custom read-only tools
    tools: list = [
        {
            "type": "text_editor_20250728",
            "name": "str_replace_based_edit_tool",
        },
        *CUSTOM_TOOLS,
    ]

    user_msg = (
        "Přečti přepisy jednání z workspace a vytvoř strukturovaný souhrn "
        "do souboru summary.md. Začni tím, že si vypíšeš obsah workspace "
        "pomocí list_files, pak čti chunk soubory popořadě a postupně "
        "buduj dokument."
    )

    messages: list[dict] = [{"role": "user", "content": user_msg}]

    n_compactions = 0
    total_input_tokens = 0
    total_output_tokens = 0
    t_start = time.monotonic()

    log.info("Starting summarizer agent | workspace=%s", workspace)
    log.info("Model=%s | compaction_trigger=%d tokens | max_turns=%d", MODEL, COMPACTION_TRIGGER_TOKENS, MAX_TURNS)

    for turn in range(MAX_TURNS):
        t_turn = time.monotonic()
        try:
            response = client.beta.messages.create(
                betas=[COMPACTION_BETA],
                model=MODEL,
                max_tokens=16384,
                system=system,
                tools=tools,
                messages=messages,
                context_management={
                    "edits": [
                        {
                            "type": "compact_20260112",
                            "trigger": {
                                "type": "input_tokens",
                                "value": COMPACTION_TRIGGER_TOKENS,
                            },
                            "instructions": COMPACTION_INSTRUCTIONS,
                        }
                    ]
                },
            )
        except anthropic.APIError as e:
            log.error("API error on turn %d: %s", turn, e)
            raise

        turn_dur = time.monotonic() - t_turn
        in_tok = response.usage.input_tokens if response.usage else 0
        out_tok = response.usage.output_tokens if response.usage else 0
        total_input_tokens += in_tok
        total_output_tokens += out_tok

        log.info(
            "Turn %d | stop=%s | in=%d out=%d tokens | %.1fs",
            turn, response.stop_reason, in_tok, out_tok, turn_dur,
        )

        # Handle compaction stop reason
        if response.stop_reason == "compaction":
            n_compactions += 1
            log.info("=== Compaction #%d triggered (total input so far: %d tokens) ===", n_compactions, total_input_tokens)
            messages.append({"role": "assistant", "content": response.content})

            if n_compactions * COMPACTION_TRIGGER_TOKENS >= 3_000_000:
                log.warning("Approaching token budget — asking agent to wrap up")
                messages.append({
                    "role": "user",
                    "content": "Blížíme se limitu tokenů. Dokonči prosím summary.md "
                               "s tím, co máš, dopiš Závěry a dolaď TL;DR. Pak napiš HOTOVO.",
                })
            continue

        # Append assistant response
        messages.append({"role": "assistant", "content": response.content})

        # Log any text output from the assistant
        text_blocks = [b.text for b in response.content if b.type == "text"]
        for text in text_blocks:
            preview = text[:200].replace("\n", " ")
            if len(text) > 200:
                preview += "…"
            log.info("  Agent text: %s", preview)

        # Check for tool use
        tool_uses = [b for b in response.content if b.type == "tool_use"]
        if not tool_uses:
            full_text = "\n".join(text_blocks)
            if "HOTOVO" in full_text.upper():
                log.info("Agent signaled HOTOVO — finishing")
                break
            log.info("  No tool calls, nudging agent to continue")
            messages.append({
                "role": "user",
                "content": "Pokračuj v práci. Pokud jsi hotov, napiš jen HOTOVO.",
            })
            continue

        # Process tool calls
        tool_results = []
        for tool_use in tool_uses:
            tool_name = tool_use.name
            tool_input = tool_use.input

            if tool_name == "str_replace_based_edit_tool":
                cmd_name = tool_input.get("command", "?")
                path = tool_input.get("path", "?")
                log.info("  Tool: text_editor/%s path=%s", cmd_name, path)
                result_text = _handle_text_editor(workspace, tool_input)
            else:
                # Summarize the tool input for logging
                if tool_name == "read_file":
                    log.info("  Tool: read_file path=%s lines=%s-%s",
                             tool_input.get("path", "?"),
                             tool_input.get("start_line", "1"),
                             tool_input.get("end_line", "EOF"))
                elif tool_name == "grep":
                    log.info("  Tool: grep pattern=%r path=%s",
                             tool_input.get("pattern", ""),
                             tool_input.get("path", "."))
                elif tool_name == "list_files":
                    log.info("  Tool: list_files path=%s", tool_input.get("path", "."))
                else:
                    log.info("  Tool: %s", tool_name)
                result_text = _handle_custom_tool(workspace, tool_name, tool_input)

            # Log result size
            result_len = len(result_text)
            if result_text.startswith("Error"):
                log.warning("  Tool result: %s", result_text[:200])
            else:
                log.info("  Tool result: %d chars", result_len)

            tool_results.append({
                "type": "tool_result",
                "tool_use_id": tool_use.id,
                "content": result_text,
            })
        messages.append({"role": "user", "content": tool_results})

    elapsed = time.monotonic() - t_start
    log.info(
        "Agent loop finished | turns=%d compactions=%d | total_in=%d total_out=%d tokens | %.0fs elapsed",
        turn + 1, n_compactions, total_input_tokens, total_output_tokens, elapsed,
    )

    # Read the final summary.md
    summary_path = os.path.join(workspace, "summary.md")
    if not os.path.isfile(summary_path):
        raise RuntimeError("Agent did not create summary.md")

    with open(summary_path, "r", encoding="utf-8") as f:
        return f.read()
