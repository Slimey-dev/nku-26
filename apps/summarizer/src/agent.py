"""Claude Agent SDK agent configuration for parliamentary summarization."""

from __future__ import annotations

import anthropic


SYSTEM_PROMPT_CHUNK = """\
Jsi expert na analýzu jednání Poslanecké sněmovny Parlamentu ČR.

Máš přístup k souboru s přepisem části jednání (chunk). Soubor je ve formátu Markdown.
- Každý projev začíná nadpisem ### s tagem [U{číslo}], jménem řečníka, stranou a časem.
- Body jednání jsou nadpisy ## s číslem a názvem bodu.
- V YAML hlavičce jsou metadata o schůzi, dni a číslo chunku.

Tvým úkolem je vytvořit strukturované shrnutí v češtině. Shrnutí musí:
1. Identifikovat hlavní projednávané body a témata
2. Pojmenovat klíčové argumenty a pozice řečníků
3. Zachytit rozhodnutí, hlasování a závěry
4. U každého tvrzení uvést přesnou referenci na zdrojový projev pomocí tagu [U{číslo}]

Výstup vytvoř PŘESNĚ v tomto JSON formátu (žádný jiný text):
{
  "summary_markdown": "## Shrnutí\\n\\nMarkdown text shrnutí...",
  "references": [
    {
      "section": "Název sekce/tématu",
      "claim": "Konkrétní tvrzení ze shrnutí",
      "sources": [
        {"file": "<název souboru>", "utterance_tag": "U42", "line_start": 10, "line_end": 30}
      ]
    }
  ]
}

DŮLEŽITÉ:
- Každé tvrzení musí mít alespoň jednu referenci
- Používej přesné tagy [U{číslo}] ze souboru
- line_start a line_end jsou čísla řádků v souboru (1-indexed)
- Piš výhradně česky
"""

SYSTEM_PROMPT_DAY_MERGE = """\
Jsi expert na analýzu jednání Poslanecké sněmovny Parlamentu ČR.

Máš k dispozici shrnutí jednotlivých chunků (částí) jednoho jednacího dne.
Každé shrnutí je v JSON formátu se summary_markdown a references.

Tvým úkolem je sloučit tato shrnutí do jednoho uceleného shrnutí dne. Musíš:
1. Sloučit duplicitní témata a body jednání
2. Zachovat chronologický průběh jednání
3. Přenést a sloučit reference na zdrojové projevy
4. Vytvořit koherentní text, ne jen zřetězení chunků

Máš také přístup k původním souborům s přepisy pro ověření detailů.

Výstup vytvoř PŘESNĚ v tomto JSON formátu (žádný jiný text):
{
  "summary_markdown": "## Shrnutí jednacího dne\\n\\n...",
  "references": [
    {
      "section": "Název sekce",
      "claim": "Tvrzení",
      "sources": [{"file": "...", "utterance_tag": "U42", "line_start": 10, "line_end": 30}]
    }
  ]
}
"""

SYSTEM_PROMPT_SESSION_MERGE = """\
Jsi expert na analýzu jednání Poslanecké sněmovny Parlamentu ČR.

Máš k dispozici shrnutí jednotlivých jednacích dnů schůze.
Každé shrnutí je v JSON formátu se summary_markdown a references.

Tvým úkolem je vytvořit celkové shrnutí schůze. Musíš:
1. Vytvořit přehled celé schůze: hlavní body, klíčová rozhodnutí, důležité debaty
2. Zachovat strukturu po dnech, ale spojit témata probíraná napříč dny
3. Přenést a sloučit reference
4. Na začátek přidat stručný executive summary (3-5 vět)

Máš přístup k původním souborům i denním shrnutím pro ověření.

Výstup vytvoř PŘESNĚ v tomto JSON formátu (žádný jiný text):
{
  "summary_markdown": "## Shrnutí schůze\\n\\n...",
  "references": [
    {
      "section": "Název sekce",
      "claim": "Tvrzení",
      "sources": [{"file": "...", "utterance_tag": "U42", "line_start": 10, "line_end": 30}]
    }
  ]
}
"""


def create_client() -> anthropic.Anthropic:
    """Create an Anthropic client (reads ANTHROPIC_API_KEY from env)."""
    return anthropic.Anthropic()


def get_system_prompt(task: str) -> str:
    """Return the system prompt for the given task type."""
    prompts = {
        "chunk": SYSTEM_PROMPT_CHUNK,
        "day_merge": SYSTEM_PROMPT_DAY_MERGE,
        "session_merge": SYSTEM_PROMPT_SESSION_MERGE,
    }
    if task not in prompts:
        raise ValueError(f"Unknown task type: {task}")
    return prompts[task]
