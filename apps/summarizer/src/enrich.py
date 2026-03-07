"""Pass 3: Web-search enrichment of parliamentary session summaries.

Architecture:
  3a (Sonnet): Identify claims/topics in the summary that benefit from web context
  3b (Haiku × N): Each sub-agent uses web_search to research one topic
  3c (Sonnet): Merge research findings into the summary with web references
"""

from __future__ import annotations

import json
import logging
import os
import time

from agent import SYNTHESIS_MODEL, EXTRACTION_MODEL
from dataset_fetch import choose_distribution, download_distribution
from dataset_prepare import prepare_artifact_for_claim
from dataset_search import search_prepared_records
from nkod import search_nkod_datasets

log = logging.getLogger("summarizer")

MAX_TOPICS = 12
HAIKU_MAX_SEARCH_USES = 3

# Domains blocked from web search results — disinformation & propaganda outlets
BLOCKED_DOMAINS = [
    # Czech disinformation sites
    "novarepublika.cz",
    "cz.sputniknews.com",
    "ceskoaktualne.cz",
    "aeronet.cz",
    "zvedavec.org",
    "bezpolitickekorektnosti.cz",
    "parlamentnilisty.cz",
    "protiproud.cz",
    "svobodnenoviny.eu",
    "tadesco.cz",
    "tydenikobcanskepravo.cz",
    "pravdive.eu",
    "pravyprostor.cz",
    "prvnizpravy.cz",
    "outsidermedia.cz",
    "nwoo.org",
    "ac24.cz",
    "cz24.news",
    "ceskezpravy.eu",
    "protiproud.info",
    "aeronet.news",
    "regionalninovinky.cz",
    "ceskavec.com",
    "dt24.cz",
    "e-republika.cz",
    "eurabia.cz",
    "narodninoviny.cz",
    "nejvic-info.cz",
    "otevrisvoumysl.cz",
    "pokec24.cz",
    "raptor-tv.cz",
    "vipnoviny.cz",
    "veksvetla.cz",
    "necenzurovanapravda.cz",
    "necenzurujeme.cz",
    "jihoceskenovinky.cz",
    "jihomoravskenovinky.cz",
    "karlovarskenovinky.cz",
    "kralovehradeckenovinky.cz",
    "moravskoslezskenovinky.cz",
    "olomouckenovinky.cz",
    "novinkyvysocina.cz",
    "pardubickenovinky.cz",
    "plzenskenovinky.cz",
    "prazskenovinky.cz",
    "stredoceskenovinky.cz",
    "usteckenovinky.cz",
    "zlinskenovinky.cz",
    "pravyprostor.net",
    "zpravy.dt24.cz",
    "zvedavec.news",
    # Russian state media & proxies
    "sputniknews.com",
    "1tv.live",
    "1tv.ru",
    "bgtrk.ru",
    "journal-neo.org",
    "journal-neo.su",
    "katehon.com",
    "ntv.ru",
    "orientalreview.org",
    "ren.tv",
    "rt.com",
    "rtarabic.com",
    "rtde.world",
    "rtde.xyz",
    "smotrim.ru",
    "snanews.de",
    "sputnikarabic.ae",
    "swentr.site",
    "tsargrad.tv",
    "tvc.ru",
    "tvzvezda.ru",
    "vgtrk.ru",
    "eadaily.com",
    "fondsk.ru",
    "lenta.ru",
    "orientalreview.su",
    "rt.rs",
    "rubaltic.ru",
    "southfront.press",
    "strategic-culture.su",
    "tvci.ru",
    "1prime.ru",
    "1tv.com",
    "1tvrus.com",
    "actualidad-rt.com",
    "adygtv.ru",
    "alaniatv.ru",
    "armeniasputnik.am",
    "armystandard.ru",
    "baltnews.com",
    "belgorodtv.ru",
    "biratv.ru",
    "br-tvr.ru",
    "cheltv.ru",
    "chgtrk.ru",
    "dontr.ru",
    "elaltay.ru",
    "esrt.online",
    "esrt.press",
    "freeintertv.com",
    "gtrf.ru",
    "gtrk-kaluga.ru",
    "gtrk-kostroma.ru",
    "gtrk-saratov.ru",
    "gtrk-volga.ru",
    "gtrk-vyatka.ru",
    "gtrk.ru",
    "gtrk.tv",
    "gtrkamur.ru",
    "gtrkchita.ru",
    "gtrkdagestan.ru",
    "gtrkkchr.ru",
    "gtrkkursk.ru",
    "gtrkmariel.ru",
    "gtrkoka.ru",
    "gtrkpskov.ru",
    "gtrksakha.ru",
    "gtrksmolensk.ru",
    "gtrktuva.ru",
    "gtrkvainah.tv",
    "ingushetiatv.ru",
    "inosmi.ru",
    "ivteleradio.ru",
    "iz.ru",
    "jinrieluosi.cn",
    "kamchatka.tv",
    "kubantv.ru",
    "live-tv-channels.org",
    "livehdtv.net",
    "lotosgtrk.ru",
    "mordoviatv.ru",
    "murman.tv",
    "noticiabrasil.net.br",
    "nsktv.ru",
    "ontvtime.tv",
    "pomorie.ru",
    "pressria.ru",
    "radiozvezda.ru",
    "region-tyumen.ru",
    "rossiyasegodnya.com",
    "rt-russian.livejournal.com",
    "rtde.life",
    "rtde.live",
    "rtde.me",
    "rtde.team",
    "rtde.tech",
    "rtde.website",
    "rtenfrance.tv",
    "russia58.tv",
    "russiatoday.ru",
    "spnfa.ir",
    "sputnik-abkhazia.info",
    "sputnik-georgia.com",
    "sputnik-ossetia.com",
    "sputnik-tj.com",
    "sputnik.az",
    "sputnik.by",
    "sputnik.kg",
    "sputnik.kz",
    "sputnikglobe.com",
    "sputniknews.cn",
    "sputniknews.in",
    "sputniknews.jp",
    "sputniknewslv.com",
    "sputnikportal.rs",
    "stavropolye.tv",
    "tok.media",
    "trt-tv.ru",
    "tv-karelia.ru",
    "tvsamara.ru",
    "tvtomsk.ru",
    "udmtv.ru",
    "ugoria.tv",
    "ukraina.ru",
    "vesti-kaliningrad.ru",
    "vesti-kalmykia.ru",
    "vesti-krasnoyarsk.ru",
    "vesti-lipetsk.ru",
    "vesti-omsk.ru",
    "vesti-perm.ru",
    "vesti-sochi.tv",
    "vesti-ural.ru",
    "vesti-yamal.ru",
    "vesti-yaroslavl.ru",
    "vesti.ru",
    "vesti22.tv",
    "vesti42.ru",
    "vesti53.com",
    "vestidv.ru",
    "vestiirk.ru",
    "vestikbr.ru",
    "vestinn.ru",
    "vestiorel.ru",
    "vestiprim.ru",
    "vestirama.ru",
    "vestitambov.ru",
    "vestitula.ru",
    "vestivrn.ru",
    "vgtrk.com",
    "vladtv.ru",
    "volgograd-trv.ru",
    "wwitv.com",
    "zvezdaweekly.ru",
    "mobileapiru.com",
    "news-front.su",
    "noticiaslatam.lat",
    "redstar.ru",
    "rg.ru",
    "ria.ru",
    "rtde.domains",
    "rtde.info",
    "rtde.online",
    "rtde.press",
    "rtde.site",
    "rtde.top",
    "rtr-planeta.com",
    "spb.ru",
    "sputniknews-uz.com",
    "sputniknews.africa",
    "sputniknews.gr",
    "sputniknews.kz",
    "sputniknews.lt",
    "sputniknews.ru",
    "voiceofeurope.com",
    "a-russia.ru",
    "allmake.net",
    "federalnoe.tv",
    "ficus.tv",
    "freedert.online",
    "galam-tv.com",
    "gipnomag.ru",
    "glaz-tv.net",
    "glaz.tv",
    "icanlive.tv",
    "kino24.online",
    "livetvcentral.com",
    "mediabay.tv",
    "naoblake.com",
    "on24tv.ru",
    "ottv.xyz",
    "ru1.su",
    "rus24tv.net",
    "russia.tv",
    "rutv.pw",
    "rutv.work",
    "serial2go.com",
    "serialrus.tv",
    "sezon.tv",
    "smotreshka.tv",
    "smotret-tv.live",
    "sputnik.tj",
    "sputnik24.tv",
    "sweet-tv.net",
    "tas-ix.tv",
    "telegoo.cc",
    "teleon.tv",
    "televizorus.online",
    "tv-100.com",
    "tv-only.online",
    "tv124.top",
    "tv159.top",
    "tv2free.ru",
    "tv38.top",
    "tv96.top",
    "tvrf.city",
    "uztv.top",
    "viaway.com",
    "vsevtv.com",
    "2tv.one",
    "awtv.ru",
    "dert.online",
    "dert.site",
    "dert.tech",
    "freeassange.tech",
    "freede.tech",
    "ictv.cc",
    "kinorai.org",
    "news-front.info",
    "news.front.su",
    "oz.sputniknews-uz.com",
    "peontv.com",
    "rossia1.online",
    "rossiya1.com",
    "rt.programmier-opa.de",
    "rtde.agency",
    "rtde.expert",
    "rtde.media",
    "rtde.org",
    "rtdefree.info",
    "rtdefree.online",
    "rtdefree.tech",
    "rtnewsde.com",
    "rtnewsde.online",
    "rtnewsde.pro",
    "rtnewsde.site",
    "rtnewsde.tech",
    "rtr-planeta.ru",
    "rutv.monster",
    "spbtv.online",
    "strategic-culture.org",
    "televizor.media",
    "tverkran.net",
    "uzbektv.net",
]

# --- Prompts ---

TOPIC_EXTRACTION_PROMPT = """\
Jsi analytik jednání Poslanecké sněmovny ČR. Dostaneš hotový souhrn jednání schůze.

Tvým úkolem je identifikovat konkrétní tvrzení, návrhy zákonů, čísla a fakta \
ze souhrnu, která by bylo užitečné ověřit nebo obohatit o kontext z webu.

Identifikuj max {max_topics} témat a pro každé vyplň:
- query: vyhledávací dotaz v češtině pro web search
- section: název sekce souhrnu, kde se tvrzení nachází
- claim: konkrétní tvrzení nebo fakt, který chceš ověřit/obohatit

PRAVIDLA:
- Zaměř se na: návrhy zákonů (čísla sněmovních tisků), jmenovaná usnesení, \
  konkrétní finanční částky, kontroverzní tvrzení poslanců, hlasování.
- NEZKOUMEJ procedurální poznámky (přerušení, změny programu).
- Dotazy piš v češtině, konkrétně a stručně.
- Výsledky odevzdej pomocí nástroje submit_topics.
"""

SEARCH_AGENT_PROMPT = """\
Jsi výzkumný asistent. Dostaneš téma nebo tvrzení z jednání Poslanecké sněmovny ČR.

Použij webové vyhledávání k nalezení relevantních informací. Hledej:
- Oficiální zdroje (psp.cz, vlada.cz, zakonyprolidi.cz)
- Zpravodajské články (irozhlas.cz, ct24.cz, novinky.cz)
- Odborné analýzy

Vrať stručnou odpověď (max 3–5 vět) s nalezenými fakty. \
U KAŽDÉHO faktu uveď zdroj v závorce.
Piš výhradně česky.
"""

ENRICHMENT_PROMPT = """\
Jsi editor souhrnu jednání Poslanecké sněmovny ČR. \
Dostaneš původní souhrn schůze a výsledky webového výzkumu k vybraným tématům.
Ke každému tématu dostaneš číslované zdroje ve tvaru [N].

Tvým úkolem je VLOŽIT doplňující kontext z webu PŘÍMO DO existujícího souhrnu \
jako rozbalovací bloky (<details>) ihned za relevantní tvrzení nebo odstavec.

Formát vloženého bloku:
<details>
<summary>Kontext z webu: {{stručný popis}}</summary>

Stručný kontext (2–4 věty) z webových zdrojů doplňující, upřesňující nebo \
ověřující tvrzení výše. Odkazuj na zdroje značkami [N].

</details>

PRAVIDLA:
- ZACHOVEJ celý původní text souhrnu beze změny (včetně [U{{id}}] referencí).
- NEVYTVÁŘEJ novou sekci na konci — VLOŽ <details> bloky přímo za relevantní odstavce.
- Každý <details> blok vlož na nový řádek ihned za odstavec, ke kterému se váže.
- Odkazuj na zdroje výhradně značkami [N] (např. [1], [2]) — NEPŘIDÁVEJ URL.
- Na konci NEPŘIDÁVEJ seznam zdrojů — ten bude doplněn automaticky.
- Pokud výzkum nepřinesl užitečné informace k danému tvrzení, nevkládej nic.
- Piš výhradně česky.
- Nepoužívej žádné emotikony.
- Vrať CELÝ souhrn s vloženými <details> bloky.
"""

NKOD_TOPICS_PROMPT = """\
Jsi analytik jednání Poslanecké sněmovny ČR. Dostaneš základní souhrn schůze bez webového obohacení.

Tvým úkolem je vytipovat tvrzení, která dávají smysl ověřovat nebo doplnit pomocí oficiálních otevřených dat z NKOD.

Pro každé téma vyplň:
- claim_id: krátký stabilní identifikátor (např. c1, c2, c3)
- section: název sekce souhrnu
- claim: konkrétní tvrzení nebo fakt
- search_query: stručný vyhledávací dotaz v češtině pro hledání datasetů
- keywords: 2 až 6 krátkých českých klíčových slov

PRAVIDLA:
- Zaměř se na měřitelné nebo oficiálně evidovatelné věci: částky, počty, hlasování, dotační programy, statistiky, registry, data ministerstev.
- Vynech procedurální poznámky a čistě hodnotící politická tvrzení.
- Vytipuj nejvýše 8 témat.
- Výsledky odevzdej pomocí nástroje submit_nkod_topics.
"""

NKOD_SELECTION_PROMPT = """\
Jsi editor, který vybírá relevantní datové sady z NKOD podle metadat.

Dostaneš:
- základní souhrn schůze
- seznam vytipovaných tvrzení
- kandidátní datové sady z NKOD

Vyber mezi 4 a 8 datovými sadami pro celý běh, pokud je to možné. Pokud jich je použitelných méně, vrať méně.

Pro každou vybranou datovou sadu vyplň:
- claim_id
- dataset_iri
- selected_distribution_iri
- selection_reason
- expected_locator_type
- expected_fields

PRAVIDLA:
- Posuzuj pouze metadata datových sad, neodvozuj z nich pravdivost tvrzení.
- Použij základní souhrn, ne webově obohacený souhrn.
- Preferuj strojově čitelné a přímo stahovatelné distribuce.
- Nevybírej zjevné duplicity.
- Výsledky odevzdej pomocí nástroje submit_nkod_selection.
"""

NKOD_EXTRACTION_PROMPT = """\
Jsi datový analytik. Dostaneš metadata a počáteční výřez jedné datové sady a konkrétní tvrzení.

Tvým úkolem je vytěžit pouze to, co jde přímo doložit z dodaných záznamů nebo z výsledků nástroje `search_dataset`.

Vrať JSON objekt s poli:
- claim_id
- section
- claim
- evidence_text
- supports_claim
- confidence
- dataset_iri
- dataset_title
- distribution_url
- item_id
- locator

PRAVIDLA:
- Nehádej, používej pouze dodané záznamy.
- Pokud relevantní řádek nebo záznam není v počátečním výřezu zjevný, použij nástroj `search_dataset`.
- Hledej zejména podle čísel, identifikátorů, názvů polí a klíčových slov z tvrzení.
- Každé tvrzení musí mít konkrétní locator.
- Pokud výřez neobsahuje dost důkazů, vrať prázdný evidence_text a supports_claim = false.
- Piš česky.
"""

NKOD_INJECTION_PROMPT = """\
Jsi editor souhrnu jednání Poslanecké sněmovny ČR.

Dostaneš již webově obohacený souhrn a k tomu zvlášť oficiální kontext z NKOD.

Tvým úkolem je vložit pouze nové NKOD bloky do existujícího souhrnu.

Formát vloženého bloku:
<details>
<summary>Kontext z dat: {{stručný popis}}</summary>

Stručné shrnutí toho, co uvádí oficiální dataset. Odkazuj pouze značkami [D1], [D2], ...

</details>

PRAVIDLA:
- Zachovej celý existující souhrn i jeho webové bloky beze změny, pokud to není nutné pro vložení NKOD bloku.
- Zachovej všechny původní reference [U{id}] i případné webové reference.
- Nevkládej URL přímo do textu.
- Vlož NKOD bloky jen tam, kde přinášejí užitečný kontext.
- Na konec můžeš přidat sekci **Datové zdroje (NKOD):** se seznamem [D1], [D2], ... pokud byly nějaké zdroje použity.
- Piš výhradně česky.
- Vrať celý výsledný souhrn.
"""


def _write_json_file(path: str, data: object) -> None:
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2)


def identify_topics(client, summary_md: str) -> list[dict]:
    """Pass 3a: Sonnet identifies claims/topics to research via tool_use."""
    prompt = TOPIC_EXTRACTION_PROMPT.replace("{max_topics}", str(MAX_TOPICS))

    topic_tool = {
        "name": "submit_topics",
        "description": "Submit the list of identified topics for web research.",
        "input_schema": {
            "type": "object",
            "properties": {
                "topics": {
                    "type": "array",
                    "description": f"List of topics to research (max {MAX_TOPICS}).",
                    "items": {
                        "type": "object",
                        "properties": {
                            "query": {
                                "type": "string",
                                "description": "Vyhledávací dotaz v češtině.",
                            },
                            "section": {
                                "type": "string",
                                "description": "Název sekce souhrnu.",
                            },
                            "claim": {
                                "type": "string",
                                "description": "Konkrétní tvrzení nebo fakt k ověření.",
                            },
                        },
                        "required": ["query", "section", "claim"],
                    },
                },
            },
            "required": ["topics"],
        },
    }

    t0 = time.monotonic()
    log.info("Pass3a | topic extraction | >>> USER (%d chars)", len(summary_md))

    response = client.messages.create(
        model=SYNTHESIS_MODEL,
        max_tokens=2048,
        system=prompt,
        tools=[topic_tool],
        tool_choice={"type": "tool", "name": "submit_topics"},
        messages=[{"role": "user", "content": summary_md}],
    )

    dur = time.monotonic() - t0
    in_tok = response.usage.input_tokens if response.usage else 0
    out_tok = response.usage.output_tokens if response.usage else 0
    log.info(
        "Pass3a | topic extraction | in=%d out=%d tokens | %.1fs", in_tok, out_tok, dur
    )

    for block in response.content:
        if block.type == "tool_use" and block.name == "submit_topics":
            topics = block.input.get("topics", [])
            log.info("Pass3a | extracted %d topics via tool_use", len(topics))
            return topics[:MAX_TOPICS]

    log.warning("Pass3a | no tool_use block found in response")
    return []


def research_topic(client, topic: dict) -> dict:
    """Pass 3b: Haiku sub-agent uses web_search to research one topic."""
    query = topic.get("query", "")
    claim = topic.get("claim", "")
    section = topic.get("section", "")

    user_msg = f"Téma: {claim}\nSekce souhrnu: {section}\nVyhledej: {query}"

    t0 = time.monotonic()
    log.info("Pass3b | research | query=%s", query)

    response = client.messages.create(
        model=EXTRACTION_MODEL,
        max_tokens=1024,
        system=SEARCH_AGENT_PROMPT,
        tools=[
            {
                "type": "web_search_20250305",
                "name": "web_search",
                "max_uses": HAIKU_MAX_SEARCH_USES,
                "blocked_domains": BLOCKED_DOMAINS,
            }
        ],
        messages=[{"role": "user", "content": user_msg}],
    )

    # Handle pause_turn: keep sending back the response to let Claude continue
    while response.stop_reason == "pause_turn":
        log.info("Pass3b | research | pause_turn, continuing...")
        response = client.messages.create(
            model=EXTRACTION_MODEL,
            max_tokens=1024,
            system=SEARCH_AGENT_PROMPT,
            tools=[
                {
                    "type": "web_search_20250305",
                    "name": "web_search",
                    "max_uses": HAIKU_MAX_SEARCH_USES,
                    "blocked_domains": BLOCKED_DOMAINS,
                }
            ],
            messages=[
                {"role": "user", "content": user_msg},
                {"role": "assistant", "content": response.content},
            ],
        )

    dur = time.monotonic() - t0
    in_tok = response.usage.input_tokens if response.usage else 0
    out_tok = response.usage.output_tokens if response.usage else 0

    # Extract text and citations from response
    findings = ""
    sources: list[dict] = []

    for block in response.content:
        if block.type == "text":
            findings += block.text
            # Extract citations from text blocks
            if hasattr(block, "citations") and block.citations:
                for cite in block.citations:
                    if hasattr(cite, "url") and cite.url:
                        source = {
                            "url": cite.url,
                            "title": getattr(cite, "title", ""),
                            "cited_text": getattr(cite, "cited_text", ""),
                        }
                        # Deduplicate by URL
                        if not any(s["url"] == source["url"] for s in sources):
                            sources.append(source)

    log.info(
        "Pass3b | research | query=%s | in=%d out=%d tokens | %d sources | %.1fs",
        query,
        in_tok,
        out_tok,
        len(sources),
        dur,
    )
    log.info("Pass3b | research | <<< FINDINGS:\n%s", findings)

    return {
        "query": query,
        "section": section,
        "claim": claim,
        "findings": findings,
        "sources": sources,
    }


def enrich_summary(client, summary_md: str, research_results: list[dict]) -> str:
    """Pass 3c: Sonnet merges research findings into the summary."""
    # Build a global numbered source map
    source_map: list[dict] = []  # index = ref number - 1
    seen_urls: set[str] = set()

    # Build research context with numbered references
    research_text = ""
    for i, r in enumerate(research_results, 1):
        if not r["findings"].strip():
            continue
        research_text += f"\n\n---\n### Výzkum {i}: {r['claim']}\n"
        research_text += f"**Sekce**: {r['section']}\n"
        research_text += f"**Dotaz**: {r['query']}\n\n"
        research_text += r["findings"]
        if r["sources"]:
            research_text += "\n\n**Zdroje pro toto téma:**\n"
            for s in r["sources"]:
                url = s["url"]
                if url not in seen_urls:
                    seen_urls.add(url)
                    source_map.append(s)
                ref_num = next(
                    j + 1 for j, sm in enumerate(source_map) if sm["url"] == url
                )
                title = s.get("title", url)
                research_text += f"- [{ref_num}] {title}\n"

    user_msg = (
        f"## Původní souhrn\n\n{summary_md}\n\n"
        f"## Výsledky webového výzkumu\n{research_text}"
    )

    t0 = time.monotonic()
    log.info("Pass3c | enrichment | >>> USER (%d chars)", len(user_msg))

    response = client.messages.create(
        model=SYNTHESIS_MODEL,
        max_tokens=12000,
        system=ENRICHMENT_PROMPT,
        messages=[{"role": "user", "content": user_msg}],
    )

    dur = time.monotonic() - t0
    in_tok = response.usage.input_tokens if response.usage else 0
    out_tok = response.usage.output_tokens if response.usage else 0

    text_blocks = [b.text for b in response.content if b.type == "text"]
    enriched = "\n".join(text_blocks)

    log.info("Pass3c | enrichment | in=%d out=%d tokens | %.1fs", in_tok, out_tok, dur)
    log.info("Pass3c | enrichment | <<< ENRICHED (%d chars)", len(enriched))

    # Append numbered reference list with real URLs
    if source_map:
        enriched += "\n\n---\n\n**Zdroje:**\n\n"
        for idx, src in enumerate(source_map, 1):
            title = src.get("title") or src["url"]
            enriched += f"[{idx}] [{title}]({src['url']})\n\n"

    return enriched


def run_enrichment(client, summary_md: str) -> tuple[str, list[dict]]:
    """Orchestrate the 3-step web enrichment pass.

    Returns:
        Tuple of (enriched_summary_md, web_sources).
        web_sources is a list of {url, title, cited_text, query, section, claim}.
    """
    t_start = time.monotonic()
    log.info("=== Pass 3: Web Enrichment ===")

    # 3a: Identify topics
    topics = identify_topics(client, summary_md)
    if not topics:
        log.info("Pass3 | No topics identified for web research, skipping enrichment")
        return summary_md, []

    log.info("Pass3 | Identified %d topics for web research", len(topics))

    # 3b: Research each topic (Haiku sub-agents with web search)
    research_results: list[dict] = []
    all_sources: list[dict] = []

    for i, topic in enumerate(topics, 1):
        log.info(
            "Pass3b | Researching topic %d/%d: %s",
            i,
            len(topics),
            topic.get("query", "?"),
        )
        try:
            result = research_topic(client, topic)
            if result["findings"].strip():
                research_results.append(result)
                for source in result["sources"]:
                    web_source = {
                        **source,
                        "query": result["query"],
                        "section": result["section"],
                        "claim": result["claim"],
                    }
                    if not any(s["url"] == web_source["url"] for s in all_sources):
                        all_sources.append(web_source)
        except Exception as e:
            log.warning("Pass3b | Failed to research topic %d: %s", i, e)
            continue

    if not research_results:
        log.info("Pass3 | No useful research results, skipping enrichment")
        return summary_md, []

    # 3c: Enrich summary with research findings
    enriched_md = enrich_summary(client, summary_md, research_results)

    elapsed = time.monotonic() - t_start
    log.info(
        "Pass3 | Enrichment complete | topics=%d | researched=%d | sources=%d | %.0fs",
        len(topics),
        len(research_results),
        len(all_sources),
        elapsed,
    )

    return enriched_md, all_sources


MIN_NKOD_DATASETS = 4
MAX_NKOD_DATASETS = 8
MAX_NKOD_CANDIDATES_PER_TOPIC = 8
MAX_NKOD_TOOL_USES = 4


def identify_nkod_topics(client, base_summary_md: str) -> list[dict]:
    topic_tool = {
        "name": "submit_nkod_topics",
        "description": "Submit topics suitable for NKOD dataset lookup.",
        "input_schema": {
            "type": "object",
            "properties": {
                "topics": {
                    "type": "array",
                    "items": {
                        "type": "object",
                        "properties": {
                            "claim_id": {"type": "string"},
                            "section": {"type": "string"},
                            "claim": {"type": "string"},
                            "search_query": {"type": "string"},
                            "keywords": {
                                "type": "array",
                                "items": {"type": "string"},
                            },
                        },
                        "required": [
                            "claim_id",
                            "section",
                            "claim",
                            "search_query",
                            "keywords",
                        ],
                    },
                }
            },
            "required": ["topics"],
        },
    }

    response = client.messages.create(
        model=SYNTHESIS_MODEL,
        max_tokens=2048,
        system=NKOD_TOPICS_PROMPT,
        tools=[topic_tool],
        tool_choice={"type": "tool", "name": "submit_nkod_topics"},
        messages=[{"role": "user", "content": base_summary_md}],
    )

    for block in response.content:
        if block.type == "tool_use" and block.name == "submit_nkod_topics":
            topics = block.input.get("topics", [])
            if isinstance(topics, list):
                return topics[:MAX_NKOD_DATASETS]
    return []


def collect_nkod_candidates(
    base_summary_md: str, claim_tasks: list[dict]
) -> list[dict]:
    candidates: list[dict] = []
    seen_pairs: set[tuple[str, str]] = set()
    for task in claim_tasks:
        try:
            task_candidates = search_nkod_datasets(
                task, base_summary_md, limit=MAX_NKOD_CANDIDATES_PER_TOPIC
            )
        except Exception as exc:
            log.warning(
                "Pass4b | nkod candidate search failed | claim=%s | %s",
                task.get("claim_id", "?"),
                exc,
            )
            continue
        for candidate in task_candidates:
            pair = (candidate.get("claim_id", ""), candidate.get("dataset_iri", ""))
            if pair in seen_pairs:
                continue
            seen_pairs.add(pair)
            candidate["section"] = task.get("section", "")
            candidate["claim"] = task.get("claim", "")
            candidate["search_query"] = task.get("search_query", "")
            candidate["keywords"] = task.get("keywords", [])
            candidates.append(candidate)
    candidates.sort(key=lambda item: item.get("score", 0.0), reverse=True)
    return candidates


def select_nkod_datasets(
    client, base_summary_md: str, claim_tasks: list[dict], candidates: list[dict]
) -> list[dict]:
    if not candidates:
        return []

    selection_tool = {
        "name": "submit_nkod_selection",
        "description": "Submit the selected NKOD datasets.",
        "input_schema": {
            "type": "object",
            "properties": {
                "selections": {
                    "type": "array",
                    "items": {
                        "type": "object",
                        "properties": {
                            "claim_id": {"type": "string"},
                            "dataset_iri": {"type": "string"},
                            "selected_distribution_iri": {"type": "string"},
                            "selection_reason": {"type": "string"},
                            "expected_locator_type": {"type": "string"},
                            "expected_fields": {
                                "type": "array",
                                "items": {"type": "string"},
                            },
                        },
                        "required": [
                            "claim_id",
                            "dataset_iri",
                            "selected_distribution_iri",
                            "selection_reason",
                            "expected_locator_type",
                            "expected_fields",
                        ],
                    },
                }
            },
            "required": ["selections"],
        },
    }

    topics_text = json.dumps(claim_tasks, ensure_ascii=False, indent=2)
    candidates_text = json.dumps(candidates, ensure_ascii=False, indent=2)
    user_msg = (
        f"## Základní souhrn\n\n{base_summary_md}\n\n"
        f"## NKOD témata\n\n```json\n{topics_text}\n```\n\n"
        f"## Kandidátní datasety\n\n```json\n{candidates_text}\n```"
    )

    response = client.messages.create(
        model=SYNTHESIS_MODEL,
        max_tokens=4096,
        system=NKOD_SELECTION_PROMPT,
        tools=[selection_tool],
        tool_choice={"type": "tool", "name": "submit_nkod_selection"},
        messages=[{"role": "user", "content": user_msg}],
    )

    raw_selections: list[dict] = []
    for block in response.content:
        if block.type == "tool_use" and block.name == "submit_nkod_selection":
            raw_selections = block.input.get("selections", [])
            break

    candidate_map = {
        candidate.get("dataset_iri", ""): candidate for candidate in candidates
    }
    claim_map = {task.get("claim_id", ""): task for task in claim_tasks}
    final: list[dict] = []
    seen_datasets: set[str] = set()

    for item in raw_selections:
        dataset_iri = item.get("dataset_iri", "")
        claim_id = item.get("claim_id", "")
        if not dataset_iri or dataset_iri in seen_datasets:
            continue
        candidate = candidate_map.get(dataset_iri)
        if not candidate:
            continue
        claim_task = claim_map.get(claim_id, {})
        distribution_iri = item.get("selected_distribution_iri", "")
        selected_distribution = None
        for distribution in candidate.get("distributions", []):
            if distribution.get("distribution_iri") == distribution_iri:
                selected_distribution = distribution
                break
        if selected_distribution is None:
            selected_distribution = choose_distribution(candidate)
        if selected_distribution is None:
            continue

        seen_datasets.add(dataset_iri)
        final.append(
            {
                **item,
                "section": claim_task.get("section", candidate.get("section", "")),
                "claim": claim_task.get("claim", candidate.get("claim", "")),
                "search_query": claim_task.get(
                    "search_query", candidate.get("search_query", "")
                ),
                "keywords": claim_task.get("keywords", candidate.get("keywords", [])),
                "dataset_title": candidate.get("title", ""),
                "publisher": candidate.get("publisher", ""),
                "landing_page": candidate.get("landing_page", ""),
                "distribution": {
                    **selected_distribution,
                    "dataset_iri": dataset_iri,
                    "dataset_title": candidate.get("title", ""),
                    "publisher": candidate.get("publisher", ""),
                    "landing_page": candidate.get("landing_page", ""),
                },
            }
        )
        if len(final) >= MAX_NKOD_DATASETS:
            break

    if len(final) < MIN_NKOD_DATASETS:
        for candidate in candidates:
            dataset_iri = candidate.get("dataset_iri", "")
            if not dataset_iri or dataset_iri in seen_datasets:
                continue
            distribution = choose_distribution(candidate)
            if distribution is None:
                continue
            seen_datasets.add(dataset_iri)
            final.append(
                {
                    "claim_id": candidate.get("claim_id", ""),
                    "dataset_iri": dataset_iri,
                    "selected_distribution_iri": distribution.get(
                        "distribution_iri", ""
                    ),
                    "selection_reason": "Doplněno automaticky jako další relevantní kandidát.",
                    "expected_locator_type": "record",
                    "expected_fields": [],
                    "section": candidate.get("section", ""),
                    "claim": candidate.get("claim", ""),
                    "search_query": candidate.get("search_query", ""),
                    "keywords": candidate.get("keywords", []),
                    "dataset_title": candidate.get("title", ""),
                    "publisher": candidate.get("publisher", ""),
                    "landing_page": candidate.get("landing_page", ""),
                    "distribution": {
                        **distribution,
                        "dataset_iri": dataset_iri,
                        "dataset_title": candidate.get("title", ""),
                        "publisher": candidate.get("publisher", ""),
                        "landing_page": candidate.get("landing_page", ""),
                    },
                }
            )
            if len(final) >= MIN_NKOD_DATASETS:
                break

    return final[:MAX_NKOD_DATASETS]


def _slim_prepared_context(prepared: dict) -> dict:
    return {
        "claim_id": prepared.get("claim_id", ""),
        "section": prepared.get("section", ""),
        "claim": prepared.get("claim", ""),
        "search_query": prepared.get("search_query", ""),
        "keywords": prepared.get("keywords", []),
        "expected_fields": prepared.get("expected_fields", []),
        "dataset_iri": prepared.get("dataset_iri", ""),
        "dataset_title": prepared.get("dataset_title", ""),
        "publisher": prepared.get("publisher", ""),
        "landing_page": prepared.get("landing_page", ""),
        "distribution_url": prepared.get("distribution_url", ""),
        "media_type": prepared.get("media_type", ""),
        "prepared_path": prepared.get("prepared_path", ""),
        "record_count": len(prepared.get("records", [])),
        "preview": prepared.get("preview", []),
        "fields_hint": sorted(
            {
                key
                for record in prepared.get("records", [])[:25]
                for key in (record.get("fields", {}) or {}).keys()
            }
        )[:30],
    }


def _nkod_search_tool() -> dict:
    return {
        "name": "search_dataset",
        "description": "Search a prepared NKOD dataset artifact and return bounded matches with locators.",
        "input_schema": {
            "type": "object",
            "properties": {
                "prepared_path": {"type": "string"},
                "query": {"type": "string"},
                "mode": {
                    "type": "string",
                    "enum": ["contains", "regex", "numeric", "field"],
                },
                "field_names": {
                    "type": "array",
                    "items": {"type": "string"},
                },
                "limit": {"type": "integer"},
            },
            "required": ["prepared_path", "query"],
        },
    }


def _extract_nkod_evidence_from_prepared(client, prepared: dict) -> dict | None:
    tool = _nkod_search_tool()
    context = _slim_prepared_context(prepared)
    messages: list[dict[str, object]] = [
        {
            "role": "user",
            "content": json.dumps(context, ensure_ascii=False, indent=2),
        }
    ]

    for _ in range(MAX_NKOD_TOOL_USES + 1):
        response = client.messages.create(
            model=EXTRACTION_MODEL,
            max_tokens=1400,
            system=NKOD_EXTRACTION_PROMPT,
            tools=[tool],
            messages=messages,
        )

        tool_uses = [block for block in response.content if block.type == "tool_use"]
        if not tool_uses:
            text = "\n".join(
                block.text for block in response.content if block.type == "text"
            ).strip()
            if not text:
                return None
            try:
                start = text.find("{")
                end = text.rfind("}")
                if start == -1 or end == -1 or end <= start:
                    return None
                payload = json.loads(text[start : end + 1])
            except json.JSONDecodeError:
                log.warning("Pass4e | nkod extraction returned non-JSON response")
                return None

            if not payload.get("evidence_text", "").strip():
                return None
            return payload

        messages.append({"role": "assistant", "content": response.content})

        tool_results: list[dict[str, object]] = []
        for tool_use in tool_uses:
            try:
                result = search_prepared_records(
                    prepared_path=tool_use.input.get(
                        "prepared_path", prepared.get("prepared_path", "")
                    ),
                    query=tool_use.input.get("query", ""),
                    mode=tool_use.input.get("mode", "contains"),
                    field_names=tool_use.input.get("field_names", []),
                    limit=tool_use.input.get("limit", 10),
                )
            except Exception as exc:
                result = {
                    "matches": [],
                    "truncated": False,
                    "total_matches": 0,
                    "error": str(exc),
                }

            tool_results.append(
                {
                    "type": "tool_result",
                    "tool_use_id": tool_use.id,
                    "content": json.dumps(result, ensure_ascii=False),
                }
            )

        messages.append({"role": "user", "content": tool_results})

    log.warning("Pass4e | nkod extraction hit tool-use limit")
    return None


def collect_nkod_evidence(client, workspace: str, selections: list[dict]) -> list[dict]:
    evidence_items: list[dict] = []
    for selection in selections:
        distribution = selection.get("distribution") or {}
        artifact = download_distribution(distribution, workspace)
        if artifact is None:
            continue

        try:
            prepared = prepare_artifact_for_claim(artifact, selection)
        except Exception as exc:
            log.warning(
                "Pass4d | failed to prepare artifact | dataset=%s | %s",
                selection.get("dataset_iri", "?"),
                exc,
            )
            continue

        if prepared is None or not prepared.get("records"):
            continue

        evidence = _extract_nkod_evidence_from_prepared(client, prepared)
        if evidence is None:
            continue

        evidence_items.append(
            {
                **evidence,
                "publisher": artifact.get("publisher", ""),
                "landing_page": artifact.get("landing_page", ""),
            }
        )

    for idx, item in enumerate(evidence_items, 1):
        item["ref_id"] = f"D{idx}"

    return evidence_items


def inject_nkod_context(client, web_enriched_md: str, nkod_evidence: list[dict]) -> str:
    if not nkod_evidence:
        return web_enriched_md

    evidence_text = json.dumps(nkod_evidence, ensure_ascii=False, indent=2)
    user_msg = (
        f"## Webově obohacený souhrn\n\n{web_enriched_md}\n\n"
        f"## NKOD evidence\n\n```json\n{evidence_text}\n```"
    )
    response = client.messages.create(
        model=SYNTHESIS_MODEL,
        max_tokens=12000,
        system=NKOD_INJECTION_PROMPT,
        messages=[{"role": "user", "content": user_msg}],
    )
    text_blocks = [b.text for b in response.content if b.type == "text"]
    injected = "\n".join(text_blocks).strip()
    return injected or web_enriched_md


def run_nkod_enrichment(
    client, base_summary_md: str, web_enriched_md: str, workspace: str
) -> tuple[str, list[dict]]:
    t_start = time.monotonic()
    log.info("=== Pass 4: NKOD Enrichment ===")

    nkod_dir = os.path.join(workspace, "nkod")
    os.makedirs(nkod_dir, exist_ok=True)

    try:
        claim_tasks = identify_nkod_topics(client, base_summary_md)
        _write_json_file(os.path.join(nkod_dir, "topics.json"), claim_tasks)
        if not claim_tasks:
            return web_enriched_md, []

        candidates = collect_nkod_candidates(base_summary_md, claim_tasks)
        _write_json_file(os.path.join(nkod_dir, "candidates.json"), candidates)
        if not candidates:
            return web_enriched_md, []

        selections = select_nkod_datasets(
            client, base_summary_md, claim_tasks, candidates
        )
        _write_json_file(os.path.join(nkod_dir, "selections.json"), selections)
        if not selections:
            return web_enriched_md, []

        nkod_sources = collect_nkod_evidence(client, workspace, selections)
        _write_json_file(os.path.join(nkod_dir, "sources.json"), nkod_sources)
        if not nkod_sources:
            return web_enriched_md, []

        final_md = inject_nkod_context(client, web_enriched_md, nkod_sources)
        elapsed = time.monotonic() - t_start
        log.info(
            "Pass4 | NKOD enrichment complete | topics=%d | candidates=%d | selections=%d | sources=%d | %.0fs",
            len(claim_tasks),
            len(candidates),
            len(selections),
            len(nkod_sources),
            elapsed,
        )
        return final_md, nkod_sources
    except Exception as exc:
        log.warning(
            "Pass4 | NKOD enrichment failed, falling back to web-only summary: %s", exc
        )
        return web_enriched_md, []
