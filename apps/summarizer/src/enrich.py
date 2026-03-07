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
from nkod import run_sparql_query, simplify_bindings, fetch_dataset_distributions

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

NKOD_SEARCH_PROMPT = """\
Jsi analytik jednání Poslanecké sněmovny ČR. Dostaneš souhrn jednání schůze.

Tvým úkolem je najít v Národním katalogu otevřených dat (NKOD) datové sady, \
které poskytnou oficiální datový kontext k diskutovaným tématům. \
Nehledáš "důkazy" — hledáš statistiky, registry a číselníky, které doplní \
kontext k tvrzením poslanců.

Preferuj datasety, které:
- Obsahují číselná data (rozpočty, statistiky, přehledy)
- Jsou ve formátu CSV/TSV (lépe zpracovatelné než velké JSON/XML soubory)
- Mají rozumnou velikost (ne stovky MB)
- Jsou z relevantních institucí (ČSÚ, MF ČR, MPSV, SZIF, ČNB…)

Máš k dispozici SPARQL endpoint: https://data.gov.cz/sparql
Katalog používá slovník DCAT/DCT. Hlavní třídy a vlastnosti:
- dcat:Dataset — datová sada
- dct:title — název (typicky @cs)
- dct:description — popis
- dcat:keyword — klíčová slova
- dct:publisher / foaf:name — vydavatel

Prefixy:
PREFIX dcat: <http://www.w3.org/ns/dcat#>
PREFIX dct: <http://purl.org/dc/terms/>
PREFIX foaf: <http://xmlns.com/foaf/0.1/>

PRAVIDLA PRO SPARQL:
- Piš JEDNODUCHÉ dotazy — hledej jen datasety (title, description, keywords). \
  NIKDY nepřipojuj distribuce (dcat:distribution) — ty se stáhnou automaticky.
- Pro textové hledání používej CONTAINS(LCASE(STR(?title)), "hledaný výraz").
- LIMIT výsledky na max 20.
- Používej vždy FILTER pro jazyk: FILTER(LANG(?title) = "" || LANGMATCHES(LANG(?title), "cs"))
- Netlač příliš mnoho podmínek do jednoho dotazu — raději udělej víc jednodušších dotazů.
- SPARQL SELECT musí vždy obsahovat ?dataset — to je plná IRI datové sady, kterou potom \
  použiješ jako dataset_iri při odevzdání výběru.

POSTUP:
1. Přečti souhrn a identifikuj témata: rozpočet, sociální politika, zdravotnictví, \
   doprava, dotace, legislativa, kriminalita apod.
2. Pro každé téma vyhledej datasety pomocí search_nkod — piš stručné SPARQL dotazy. \
   Používej krátká klíčová slova — "rozpočet", "výdaje", "zaměstnanost", "statistika" apod.
3. Prohlédni výsledky a vyber 4–8 nejrelevantnějších datasetů.
4. MUSÍŠ skončit voláním submit_nkod_selections — i pokud najdeš jen málo datasetů. \
   Jako dataset_iri použij přesnou hodnotu pole "dataset" z SPARQL výsledku. \
   Bez finálního odevzdání se výsledky hledání ztratí.

DŮLEŽITÉ: VŽDY zakonči konverzaci voláním submit_nkod_selections.
"""

NKOD_EXTRACTION_PROMPT = """\
Jsi datový analytik. Dostaneš metadata a počáteční výřez jedné datové sady a konkrétní tvrzení z parlamentního jednání.

Tvým úkolem je najít v datech relevantní kontext k tvrzení. Nemusí jít o přímý důkaz — \
stačí oficiální data, která poskytují užitečné pozadí k diskutovanému tématu.

Příklady užitečného kontextu:
- Tvrzení o dotacích → celkové objemy dotací v dané oblasti, počet příjemců
- Tvrzení o rozpočtu → historické údaje o příjmech/výdajích v dané kapitole
- Tvrzení o kriminalitě → statistiky trestných činů v relevantní kategorii
- Tvrzení o zaměstnanosti → data o nezaměstnanosti, aktivní politice zaměstnanosti

Vrať JSON objekt s poli:
- claim_id
- section
- claim
- evidence_text (stručné shrnutí relevantních dat, max 2–3 věty)
- context_type: "direct" | "contextual" | "statistical"
- supports_claim (true/false/null — null pokud data přímo nepotvrzují ani nevyvrací)
- confidence (0.0–1.0)
- dataset_iri
- dataset_title
- distribution_url
- item_id (identifikátor nejrelevantnějšího záznamu)
- locator

PRAVIDLA:
- Nehádej konkrétní hodnoty — piš pouze to, co je v datech.
- Pokud relevantní řádek nebo záznam není v počátečním výřezu zjevný, použij nástroj `search_dataset`.
- Hledej podle klíčových slov, čísel, názvů polí a kategorií z tvrzení.
- I agregátní statistiky (celkové částky, počty) jsou užitečný kontext.
- Pokud data nemají žádnou souvislost s tvrzením, vrať prázdný evidence_text.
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


MAX_NKOD_DATASETS = 8
MAX_NKOD_TOOL_USES = 4


def search_and_select_nkod_datasets(client, base_summary_md: str) -> list[dict]:
    """Sonnet searches NKOD via SPARQL tool-use and selects relevant datasets."""

    search_tool = {
        "name": "search_nkod",
        "description": (
            "Execute a SPARQL query against the NKOD endpoint (data.gov.cz/sparql). "
            "Returns simplified results as a list of dicts. Each result has a 'dataset' "
            "field containing the full dataset IRI — use this value as dataset_iri when "
            "submitting selections. Write simple queries — search only datasets "
            "(title, description, keywords), do NOT join distributions."
        ),
        "input_schema": {
            "type": "object",
            "properties": {
                "sparql_query": {
                    "type": "string",
                    "description": "A SPARQL SELECT query to run against the NKOD endpoint.",
                }
            },
            "required": ["sparql_query"],
        },
    }

    selection_tool = {
        "name": "submit_nkod_selections",
        "description": (
            "Submit the selected NKOD datasets. Each dataset will be downloaded and "
            "searched for evidence. Use the full dataset IRI from the 'dataset' field "
            "of search results as dataset_iri. MUST be called to finish the task."
        ),
        "input_schema": {
            "type": "object",
            "properties": {
                "selections": {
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
                            "dataset_iri": {
                                "type": "string",
                                "description": "Full IRI of the dataset — copy the 'dataset' field from search results.",
                            },
                            "dataset_title": {"type": "string"},
                            "selection_reason": {"type": "string"},
                        },
                        "required": [
                            "claim_id",
                            "dataset_iri",
                            "dataset_title",
                            "selection_reason",
                        ],
                    },
                }
            },
            "required": ["selections"],
        },
    }

    tools = [search_tool, selection_tool]
    messages: list[dict] = [{"role": "user", "content": base_summary_md}]
    max_search_turns = 10

    t0 = time.monotonic()
    log.info("Pass4a | nkod search+select | starting agentic SPARQL loop")

    for turn in range(max_search_turns):
        extra_kwargs: dict = {}
        if turn == max_search_turns - 1:
            # Force Sonnet to submit on the last turn
            extra_kwargs["tool_choice"] = {"type": "tool", "name": "submit_nkod_selections"}
            log.info("Pass4a | forcing submit_nkod_selections on last turn %d", turn + 1)

        response = client.messages.create(
            model=SYNTHESIS_MODEL,
            max_tokens=4096,
            system=NKOD_SEARCH_PROMPT,
            tools=tools,
            messages=messages,
            **extra_kwargs,
        )

        # Log any text blocks
        for block in response.content:
            if block.type == "text" and block.text.strip():
                log.info("Pass4a | model text | turn=%d | %s", turn + 1, block.text[:200])

        # Check if we got the final selection
        for block in response.content:
            if block.type == "tool_use" and block.name == "submit_nkod_selections":
                selections = block.input.get("selections", [])
                log.info(
                    "Pass4a | search+select DONE | turns=%d | selections=%d | %.1fs",
                    turn + 1,
                    len(selections),
                    time.monotonic() - t0,
                )
                for i, sel in enumerate(selections):
                    log.info(
                        "Pass4a |   sel %d: iri=%s title=%s",
                        i + 1,
                        sel.get("dataset_iri", "?")[:100],
                        sel.get("dataset_title", "?")[:80],
                    )
                return selections[:MAX_NKOD_DATASETS]

        tool_uses = [b for b in response.content if b.type == "tool_use"]
        if not tool_uses:
            log.warning(
                "Pass4a | model stopped without tools | turn=%d | stop=%s",
                turn + 1, response.stop_reason,
            )
            # Nudge model to submit
            messages.append({"role": "assistant", "content": response.content})
            messages.append({
                "role": "user",
                "content": "Odevzdej výběr pomocí submit_nkod_selections. Pokud nemáš žádné datasety, odevzdej prázdný seznam.",
            })
            continue

        messages.append({"role": "assistant", "content": response.content})

        tool_results: list[dict] = []
        for tool_use in tool_uses:
            if tool_use.name == "search_nkod":
                sparql = tool_use.input.get("sparql_query", "")
                log.info("Pass4a | sparql | turn=%d | %s", turn + 1, sparql[:500])
                try:
                    raw = run_sparql_query(sparql)
                    bindings = raw.get("results", {}).get("bindings", [])
                    simplified = simplify_bindings(bindings)
                    result_text = json.dumps(simplified[:20], ensure_ascii=False, indent=2)
                    if len(simplified) > 20:
                        result_text += f"\n... ({len(simplified)} total results, showing first 20)"
                    log.info("Pass4a | sparql results=%d | turn=%d", len(simplified), turn + 1)
                except Exception as exc:
                    result_text = json.dumps({"error": str(exc)}, ensure_ascii=False)
                    log.warning("Pass4a | sparql FAILED | turn=%d | %s", turn + 1, exc)

                tool_results.append({
                    "type": "tool_result",
                    "tool_use_id": tool_use.id,
                    "content": result_text,
                })
            else:
                tool_results.append({
                    "type": "tool_result",
                    "tool_use_id": tool_use.id,
                    "content": "Unknown tool",
                    "is_error": True,
                })

        messages.append({"role": "user", "content": tool_results})

    log.warning("Pass4a | exhausted %d turns without selections", max_search_turns)
    return []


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
    context_json = json.dumps(context, ensure_ascii=False, indent=2)
    messages: list[dict[str, object]] = [
        {
            "role": "user",
            "content": context_json,
        }
    ]

    ds_label = prepared.get("dataset_title", "?")[:50]
    log.info(
        "Pass4e | haiku INPUT | %s | claim=%s | records=%d | preview_rows=%d | fields=%s",
        ds_label,
        context.get("claim", "?")[:80],
        context.get("record_count", 0),
        len(context.get("preview", [])),
        context.get("fields_hint", []),
    )
    log.info("Pass4e | haiku CONTEXT (first 1500 chars) | %s | %s", ds_label, context_json[:1500])

    for turn in range(MAX_NKOD_TOOL_USES + 1):
        response = client.messages.create(
            model=EXTRACTION_MODEL,
            max_tokens=2000,
            system=NKOD_EXTRACTION_PROMPT,
            tools=[tool],
            messages=messages,
        )

        log.info(
            "Pass4e | haiku RESPONSE turn=%d | %s | stop=%s | blocks=%d",
            turn + 1, ds_label, response.stop_reason,
            len(response.content),
        )

        tool_uses = [block for block in response.content if block.type == "tool_use"]
        if not tool_uses:
            text = "\n".join(
                block.text for block in response.content if block.type == "text"
            ).strip()
            log.info(
                "Pass4e | haiku FINAL TEXT | %s | len=%d | text=%s",
                ds_label, len(text), text[:2000],
            )
            if not text:
                return None
            try:
                start = text.find("{")
                end = text.rfind("}")
                if start == -1 or end == -1 or end <= start:
                    log.warning("Pass4e | haiku no JSON object in text | %s", ds_label)
                    return None
                payload = json.loads(text[start : end + 1])
            except json.JSONDecodeError:
                log.warning("Pass4e | nkod extraction returned non-JSON response | %s", ds_label)
                return None

            evidence = payload.get("evidence_text", "").strip()
            log.info(
                "Pass4e | haiku PARSED | %s | evidence_text=%s | supports=%s | confidence=%s",
                ds_label, evidence[:200] if evidence else "(empty)",
                payload.get("supports_claim"), payload.get("confidence"),
            )
            if not evidence:
                return None
            return payload

        messages.append({"role": "assistant", "content": response.content})

        tool_results: list[dict[str, object]] = []
        for tool_use in tool_uses:
            log.info(
                "Pass4e | haiku TOOL CALL turn=%d | %s | query=%s | mode=%s | fields=%s",
                turn + 1, ds_label,
                tool_use.input.get("query", "?")[:100],
                tool_use.input.get("mode", "contains"),
                tool_use.input.get("field_names", []),
            )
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

            log.info(
                "Pass4e | haiku TOOL RESULT turn=%d | %s | matches=%d | truncated=%s",
                turn + 1, ds_label,
                result.get("total_matches", 0),
                result.get("truncated", False),
            )
            if result.get("matches"):
                first = result["matches"][0]
                log.info(
                    "Pass4e | haiku TOP MATCH turn=%d | %s | score=%.1f | text=%s",
                    turn + 1, ds_label,
                    first.get("score", 0),
                    first.get("matched_text", "")[:300],
                )

            tool_results.append(
                {
                    "type": "tool_result",
                    "tool_use_id": tool_use.id,
                    "content": json.dumps(result, ensure_ascii=False),
                }
            )

        messages.append({"role": "user", "content": tool_results})

    log.warning("Pass4e | nkod extraction hit tool-use limit | %s", ds_label)
    return None


def collect_nkod_evidence(client, workspace: str, selections: list[dict]) -> list[dict]:
    evidence_items: list[dict] = []
    for i, selection in enumerate(selections, 1):
        ds_title = selection.get("dataset_title", "?")[:60]
        ds_iri = selection.get("dataset_iri", "?")[:80]
        distribution = selection.get("distribution") or {}
        dl_url = distribution.get("download_url") or distribution.get("access_url") or "no-url"
        log.info(
            "Pass4d | download %d/%d | %s | url=%s",
            i, len(selections), ds_title, dl_url[:120],
        )

        artifact = download_distribution(distribution, workspace)
        if artifact is None:
            log.warning("Pass4d | download FAILED | %s | %s", ds_title, ds_iri)
            continue
        log.info(
            "Pass4d | downloaded OK | %s | path=%s",
            ds_title, artifact.get("artifact_path", ""),
        )

        try:
            prepared = prepare_artifact_for_claim(artifact, selection)
        except Exception as exc:
            log.warning("Pass4d | prepare FAILED | %s | %s", ds_title, exc)
            continue

        if prepared is None or not prepared.get("records"):
            log.warning("Pass4d | no records after prepare | %s", ds_title)
            continue
        log.info(
            "Pass4d | prepared OK | %s | records=%d",
            ds_title, len(prepared.get("records", [])),
        )

        log.info(
            "Pass4e | Haiku extract | %s | claim=%s",
            ds_title, selection.get("claim", "?")[:60],
        )
        evidence = _extract_nkod_evidence_from_prepared(client, prepared)
        if evidence is None:
            log.info("Pass4e | no evidence | %s", ds_title)
            continue

        log.info(
            "Pass4e | evidence OK | %s | supports=%s | confidence=%s",
            ds_title,
            evidence.get("supports_claim"),
            evidence.get("confidence"),
        )
        evidence_items.append(
            {
                **evidence,
                "publisher": artifact.get("publisher", ""),
                "landing_page": artifact.get("landing_page", ""),
            }
        )

    for idx, item in enumerate(evidence_items, 1):
        item["ref_id"] = f"D{idx}"

    log.info(
        "Pass4e | collection done | %d evidence from %d selections",
        len(evidence_items), len(selections),
    )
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
        # Step 1: Sonnet searches NKOD and selects datasets
        log.info("Pass4 | step1: Sonnet SPARQL search + selection")
        selections = search_and_select_nkod_datasets(client, base_summary_md)
        _write_json_file(os.path.join(nkod_dir, "selections.json"), selections)
        log.info("Pass4 | step1 done | %d selections", len(selections))
        if not selections:
            log.info("Pass4 | no selections — skipping NKOD")
            return web_enriched_md, []

        # Step 2: Fetch distributions for each selected dataset
        log.info("Pass4 | step2: fetching distributions for %d datasets", len(selections))
        for sel in selections:
            dataset_iri = sel.get("dataset_iri", "")
            if not dataset_iri:
                log.warning("Pass4b | selection has EMPTY dataset_iri | title=%s", sel.get("dataset_title", "?"))
                continue
            log.info("Pass4b | fetch distributions | %s", dataset_iri[:120])
            try:
                distributions = fetch_dataset_distributions(dataset_iri)
            except Exception as exc:
                log.warning(
                    "Pass4b | fetch distributions FAILED | %s | %s",
                    dataset_iri[:80], exc,
                )
                distributions = []
            log.info(
                "Pass4b | got %d distributions | %s",
                len(distributions), sel.get("dataset_title", "?")[:60],
            )
            for d in distributions:
                dl = d.get("download_url") or d.get("access_url") or ""
                log.info(
                    "Pass4b |   dist: media=%s fmt=%s url=%s",
                    d.get("media_type", "")[:40],
                    d.get("format", "")[:40],
                    dl[:80],
                )
            best = choose_distribution({"distributions": distributions})
            if best:
                dl = best.get("download_url") or best.get("access_url") or ""
                log.info("Pass4b | PICKED distribution | url=%s", dl[:100])
                sel["distribution"] = {
                    **best,
                    "dataset_iri": dataset_iri,
                    "dataset_title": sel.get("dataset_title", ""),
                    "publisher": sel.get("publisher", ""),
                    "landing_page": sel.get("landing_page", ""),
                }
            else:
                log.warning(
                    "Pass4b | NO suitable distribution (all %d rejected) | %s",
                    len(distributions), sel.get("dataset_title", "?")[:60],
                )

        downloadable = [s for s in selections if s.get("distribution")]
        log.info(
            "Pass4 | step2 done | %d/%d have downloadable distributions",
            len(downloadable), len(selections),
        )
        if not downloadable:
            log.info("Pass4 | no downloadable distributions — skipping")
            return web_enriched_md, []

        # Step 3: Download files, prepare, extract evidence with Haiku
        log.info("Pass4 | step3: download + Haiku extraction for %d datasets", len(downloadable))
        nkod_sources = collect_nkod_evidence(client, workspace, downloadable)
        _write_json_file(os.path.join(nkod_dir, "sources.json"), nkod_sources)
        log.info("Pass4 | step3 done | %d evidence items", len(nkod_sources))
        if not nkod_sources:
            log.info("Pass4 | no evidence — skipping injection")
            return web_enriched_md, []

        # Step 4: Inject NKOD context into summary
        log.info("Pass4 | step4: injecting %d evidence items", len(nkod_sources))
        final_md = inject_nkod_context(client, web_enriched_md, nkod_sources)
        elapsed = time.monotonic() - t_start
        log.info(
            "Pass4 | NKOD DONE | selections=%d | downloaded=%d | evidence=%d | %.0fs",
            len(selections), len(downloadable), len(nkod_sources), elapsed,
        )
        return final_md, nkod_sources
    except Exception as exc:
        log.warning("Pass4 | NKOD FAILED: %s", exc, exc_info=True)
        return web_enriched_md, []
