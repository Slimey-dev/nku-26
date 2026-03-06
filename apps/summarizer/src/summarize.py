"""Summarization tasks using Claude Agent SDK with file-based tools."""

from __future__ import annotations

import json
import os
import subprocess
from pathlib import Path

import anthropic

from agent import create_client, get_system_prompt

MODEL = "claude-sonnet-4-20250514"

# Tools Claude can use to read/search the workspace files
TOOLS: list[anthropic.types.ToolParam] = [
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
    {
        "name": "word_count",
        "description": "Count lines, words, and characters in a file.",
        "input_schema": {
            "type": "object",
            "properties": {
                "path": {
                    "type": "string",
                    "description": "File path relative to workspace root.",
                },
            },
            "required": ["path"],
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


def _handle_tool_call(workspace: str, tool_name: str, tool_input: dict) -> str:
    """Execute a tool call and return the result as a string."""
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
        # Prefix each line with its number for reference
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
            # Make paths relative to workspace
            base = str(Path(workspace).resolve())
            output = output.replace(base + "/", "")
            # Limit output size to avoid overwhelming context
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

    elif tool_name == "word_count":
        file_path = _resolve_path(workspace, tool_input["path"])
        if not os.path.isfile(file_path):
            return f"Error: File not found: {tool_input['path']}"
        with open(file_path, "r", encoding="utf-8") as f:
            content = f.read()
        lines = content.count("\n") + (1 if content and not content.endswith("\n") else 0)
        words = len(content.split())
        chars = len(content)
        return f"Lines: {lines}, Words: {words}, Characters: {chars}"

    return f"Error: Unknown tool: {tool_name}"


def run_agent(
    workspace: str,
    task: str,
    user_message: str,
    max_turns: int = 20,
) -> dict:
    """Run the Claude agent loop with file tools until it produces a final answer.

    Args:
        workspace: Absolute path to workspace directory.
        task: One of 'chunk', 'day_merge', 'session_merge'.
        user_message: The initial user prompt with instructions.
        max_turns: Maximum agentic loop iterations.

    Returns:
        Parsed JSON dict with summary_markdown and references.
    """
    client = create_client()
    system_prompt = get_system_prompt(task)

    messages: list[dict] = [{"role": "user", "content": user_message}]

    for _turn in range(max_turns):
        response = client.messages.create(
            model=MODEL,
            max_tokens=16384,
            system=system_prompt,
            tools=TOOLS,
            messages=messages,
        )

        # Collect all content blocks
        assistant_content = response.content
        messages.append({"role": "assistant", "content": assistant_content})

        # Check if there are tool use blocks
        tool_uses = [b for b in assistant_content if b.type == "tool_use"]
        if not tool_uses:
            # No tools called — extract the text response
            text_blocks = [b.text for b in assistant_content if b.type == "text"]
            raw = "\n".join(text_blocks)
            return _parse_json_response(raw)

        # Process tool calls and build tool results
        tool_results = []
        for tool_use in tool_uses:
            result_text = _handle_tool_call(workspace, tool_use.name, tool_use.input)
            tool_results.append(
                {
                    "type": "tool_result",
                    "tool_use_id": tool_use.id,
                    "content": result_text,
                }
            )
        messages.append({"role": "user", "content": tool_results})

    raise RuntimeError(f"Agent did not produce final answer within {max_turns} turns")


def _parse_json_response(raw: str) -> dict:
    """Extract JSON from Claude's response, handling markdown code fences."""
    text = raw.strip()
    # Strip markdown code fences if present
    if text.startswith("```"):
        lines = text.split("\n")
        # Remove first and last lines (fences)
        lines = [l for l in lines if not l.strip().startswith("```")]
        text = "\n".join(lines)
    return json.loads(text)


def summarize_chunk(workspace: str, chunk_file: str) -> dict:
    """Summarize a single chunk file."""
    user_msg = (
        f"Přečti soubor '{chunk_file}' a vytvoř jeho strukturované shrnutí. "
        f"Nejdříve si soubor přečti celý, abys porozuměl kontextu. "
        f"Pak identifikuj klíčové body, argumenty a rozhodnutí. "
        f"U každého tvrzení uveď referenci na konkrétní projev pomocí tagu [U{{číslo}}] a čísla řádků."
    )
    return run_agent(workspace, "chunk", user_msg)


def merge_day_summaries(workspace: str, day_dir: str, chunk_summaries: list[str]) -> dict:
    """Merge chunk summaries into a single day summary."""
    summaries_list = "\n".join(f"- {s}" for s in chunk_summaries)
    user_msg = (
        f"Shrnutí chunků pro den '{day_dir}' jsou v těchto souborech:\n{summaries_list}\n\n"
        f"Přečti si všechna shrnutí a také nahlédni do původních chunk souborů v adresáři '{day_dir}/' "
        f"pro ověření detailů. Vytvoř ucelené shrnutí celého jednacího dne. "
        f"Spoj duplicitní témata, zachovej chronologii a přenes reference."
    )
    return run_agent(workspace, "day_merge", user_msg)


def merge_session_summaries(workspace: str, day_summaries: list[str]) -> dict:
    """Merge day summaries into a session summary."""
    summaries_list = "\n".join(f"- {s}" for s in day_summaries)
    user_msg = (
        f"Shrnutí jednotlivých dnů schůze jsou v těchto souborech:\n{summaries_list}\n\n"
        f"Přečti si všechna denní shrnutí. Vytvoř celkové shrnutí celé schůze. "
        f"Na začátek přidej executive summary (3-5 vět). "
        f"Spoj témata probíraná napříč dny, zachovej reference."
    )
    return run_agent(workspace, "session_merge", user_msg)
