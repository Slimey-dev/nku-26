import argparse
import hashlib
import json
import re
import time
from datetime import datetime
from pathlib import Path
from urllib.parse import urljoin, urlparse

import requests
from bs4 import BeautifulSoup, Tag


PARSER_VERSION = "psp-ingest-v1"

NOISE_PREFIXES = (
    "Přejít na hlavní navigaci",
    "Přejít na navigaci sekce",
    "Nacházíte se:",
    "Dolů Další",
    "Horní část stránky",
    "Děkujeme za vaši návštěvu.",
    "© Poslanecká sněmovna Parlamentu České republiky",
    "Telefon na spojovatelku:",
    "Informace dle zákona 106/1999 Sb.",
)

NOISE_EXACT = {
    "YouTube",
    "Facebook",
    "Twitter",
    "Instagram",
    "English",
    "Přihlásit/registrovat se do ISP",
}

MONTH_REPLACEMENTS = {
    "ledna": "1.",
    "února": "2.",
    "března": "3.",
    "dubna": "4.",
    "května": "5.",
    "června": "6.",
    "července": "7.",
    "srpna": "8.",
    "září": "9.",
    "října": "10.",
    "listopadu": "11.",
    "prosince": "12.",
}

PARTY_NORMALIZATION = {
    "ANO2011": "ANO 2011",
    "ANO 2011": "ANO 2011",
}


def normalize_ws(value: str) -> str:
    return re.sub(r"\s+", " ", value or "").strip()


def normalize_party_label(value: str | None) -> str | None:
    if value is None:
        return None
    normalized = normalize_ws(value)
    if normalized.startswith("Poslanecký klub "):
        normalized = normalized.removeprefix("Poslanecký klub ")
    return PARTY_NORMALIZATION.get(normalized, normalized) or None


def parse_psp_person_id(url: str) -> int | None:
    m = re.search(r"[?&]id=(\d+)", url)
    if not m:
        return None
    return int(m.group(1))


def parse_vote_g(url: str) -> int | None:
    m = re.search(r"[?&]g=(\d+)", url)
    if not m:
        return None
    return int(m.group(1))


def make_agenda_anchor(agenda_number: int | None, title: str) -> str:
    if agenda_number and agenda_number > 0:
        return f"agenda-{agenda_number}"
    normalized = re.sub(r"[^a-z0-9]+", "-", title.lower()).strip("-")
    return f"agenda-0-{normalized or 'procedural'}"


def normalize_vote_title(raw_title: str, agenda_title: str | None) -> str:
    raw_title = normalize_ws(raw_title)
    agenda_title = normalize_ws(agenda_title or "")
    if not raw_title:
        return agenda_title
    if not agenda_title:
        return raw_title
    if re.match(r"^\d+\.\s+", agenda_title):
        agenda_title = re.sub(r"^\d+\.\s+", "", agenda_title)
    return agenda_title if agenda_title.startswith(raw_title) else raw_title


def parse_cz_datetime_to_iso(raw: str) -> str | None:
    value = normalize_ws(raw)
    for fmt in ("%d. %m. %Y %H:%M:%S", "%d. %m. %Y %H:%M"):
        try:
            return datetime.strptime(value, fmt).isoformat()
        except ValueError:
            continue
    return None


def parse_cz_date_to_iso(raw: str) -> str | None:
    value = normalize_ws(raw)
    for fmt in ("%d. %m. %Y", "%d.%m.%Y"):
        try:
            return datetime.strptime(value, fmt).date().isoformat()
        except ValueError:
            continue
    return None


def parse_long_cz_date_to_iso(raw: str) -> str | None:
    value = normalize_ws(raw)
    for month, num in MONTH_REPLACEMENTS.items():
        value = value.replace(month, num)
    return parse_cz_date_to_iso(value)


def is_noise_utterance_text(text: str) -> bool:
    if not text:
        return True
    if text in NOISE_EXACT:
        return True
    if re.search(r"^(Nahoru|Dolů|Minulý)\s+.*Další$", text):
        return True
    return any(text.startswith(prefix) for prefix in NOISE_PREFIXES)


def extract_labeled_value(text: str, label_pattern: str, next_label_patterns: tuple[str, ...]) -> str | None:
    boundary = "|".join(next_label_patterns)
    match = re.search(rf"{label_pattern}\s*(.+?)(?=\s*(?:{boundary})|$)", text)
    if not match:
        return None
    return normalize_ws(match.group(1)) or None


def select_speech_paragraphs(soup: BeautifulSoup):
    def has_any_class(tag, names: set[str]) -> bool:
        raw = tag.get("class")
        if isinstance(raw, list):
            classes = {str(item) for item in raw}
        elif isinstance(raw, str):
            classes = set(raw.split())
        else:
            return False
        return bool(classes & names)

    main_content = soup.select_one("#main-content")
    if not main_content:
        return soup.select("p")

    selected = []
    for p in main_content.select("p"):
        if has_any_class(p, {"no-print", "links"}):
            continue

        hidden_parent = p.find_parent(lambda tag: has_any_class(tag, {"document-nav", "no-print"}))
        if hidden_parent:
            continue

        selected.append(p)

    return selected


def extract_member_ids_from_roster(soup: BeautifulSoup) -> list[int]:
    member_ids: set[int] = set()
    for link in soup.select('a[href*="detail.sqw?id="]'):
        member_id = parse_psp_person_id(link.get("href", ""))
        if member_id is not None:
            member_ids.add(member_id)
    return sorted(member_ids)


def extract_members_from_directory_table(
    soup: BeautifulSoup, directory_url: str, term_number: int
) -> tuple[dict[int, dict], list[dict], list[dict], list[dict]]:
    members: dict[int, dict] = {}
    organizations_by_id: dict[int, dict] = {}
    memberships: list[dict] = []
    organization_types: dict[str, dict] = {
        "committee": {
            "psp_type_id": -1,
            "parent_psp_type_id": None,
            "name_cs": "Výbor",
            "name_en": "Committee",
            "general_type_key": "committee",
            "priority": 10,
            "source_url": directory_url,
        },
        "commission": {
            "psp_type_id": -2,
            "parent_psp_type_id": None,
            "name_cs": "Komise",
            "name_en": "Commission",
            "general_type_key": "commission",
            "priority": 20,
            "source_url": directory_url,
        },
        "delegation": {
            "psp_type_id": -3,
            "parent_psp_type_id": None,
            "name_cs": "Delegace",
            "name_en": "Delegation",
            "general_type_key": "delegation",
            "priority": 30,
            "source_url": directory_url,
        },
    }

    def collect_orgs(cell: Tag, org_kind: str, member_id: int) -> None:
        type_meta = organization_types[org_kind]
        for org_link in cell.find_all("a"):
            href = org_link.get("href", "")
            org_id_match = re.search(r"id=(\d+)", href)
            if not org_id_match:
                continue
            org_id = int(org_id_match.group(1))
            title = normalize_ws(org_link.get("title") or org_link.get_text(" "))
            abbr = normalize_ws(org_link.get_text(" ")) or None
            if not title:
                continue
            organizations_by_id[org_id] = {
                "psp_org_id": org_id,
                "parent_psp_org_id": None,
                "psp_type_id": type_meta["psp_type_id"],
                "term_number": term_number,
                "abbreviation": abbr,
                "name_cs": title,
                "name_en": None,
                "start_date": None,
                "end_date": None,
                "priority": type_meta["priority"],
                "is_base_membership_only": False,
                "source_url": urljoin(directory_url, href),
            }
            memberships.append(
                {
                    "member_psp_person_id": member_id,
                    "psp_org_id": org_id,
                    "valid_from": None,
                    "valid_to": None,
                    "mandate_from": None,
                    "mandate_to": None,
                    "source_url": directory_url,
                }
            )

    for link in soup.select('a[href*="detail.sqw?id="]'):
        member_id = parse_psp_person_id(link.get("href", ""))
        row = link.find_parent("tr")
        if member_id is None or row is None:
            continue

        data_cells = row.find_all("td")
        if len(data_cells) < 2:
            continue

        current = members.get(member_id, {})
        members[member_id] = {
            "psp_person_id": member_id,
            "full_name": current.get("full_name") or normalize_ws(link.get_text(" ")),
            "electoral_region": normalize_ws(data_cells[0].get_text(" ")) or current.get("electoral_region"),
            "club_name": normalize_party_label(data_cells[1].get_text(" ")) or current.get("club_name"),
            "profile_url": urljoin(directory_url, link.get("href", "")),
        }

        if len(data_cells) >= 3:
            collect_orgs(data_cells[2], "committee", member_id)
        if len(data_cells) >= 4:
            collect_orgs(data_cells[3], "commission", member_id)
        if len(data_cells) >= 5:
            collect_orgs(data_cells[4], "delegation", member_id)

    return members, list(organization_types.values()), list(organizations_by_id.values()), memberships


def merge_member_directory_data(member: dict, directory_entry: dict) -> dict:
    merged = dict(member)
    if directory_entry.get("full_name") and (not merged.get("full_name") or str(merged.get("full_name", "")).startswith("ID ")):
        merged["full_name"] = directory_entry["full_name"]
    if directory_entry.get("electoral_region"):
        merged["electoral_region"] = directory_entry["electoral_region"]
    if directory_entry.get("profile_url"):
        merged["profile_url"] = directory_entry["profile_url"]
    return merged


def ensure_directory_club_affiliation(
    affiliations: list[dict], member_id: int, club_name: str | None, source_url: str
) -> list[dict]:
    if not club_name:
        return affiliations

    normalized = normalize_party_label(club_name)
    for affiliation in affiliations:
        if affiliation.get("affiliation_type") != "club":
            continue
        if normalize_party_label(affiliation.get("affiliation_name")) == normalized:
            return affiliations

    return affiliations + [
        {
            "member_psp_person_id": member_id,
            "affiliation_type": "club",
            "affiliation_name": normalized,
            "valid_from": None,
            "valid_to": None,
            "source_url": source_url,
        }
    ]


def parse_member_profile(member_id: int, profile_url: str, soup: BeautifulSoup) -> tuple[dict, list[dict], dict | None]:
    h1 = soup.find("h1")
    full_name = normalize_ws(h1.get_text(" ")) if h1 else f"ID {member_id}"
    text = normalize_ws(soup.get_text(" "))

    birth_match = re.search(r"Narozen[ao]:\s*(\d{1,2}\.\s*\d{1,2}\.\s*\d{4})", text)
    electoral_region = extract_labeled_value(
        text,
        r"Volební kraj:",
        (r"Zvolen(?:a)? na kandidátce:", r"Seznam činností", r"Činnosti", r"Kontaktní informace"),
    )
    candidate_party = extract_labeled_value(
        text,
        r"Zvolen(?:a)? na kandidátce:",
        (r"Seznam činností", r"Činnosti", r"Kontaktní informace", r"Volba volebního období", r"Klub", r"Místo ve Sněmovně"),
    )
    seat_source = None
    seat_link = soup.find("a", title=re.compile(r"Sedadlo č\.\s*\d+"))
    if seat_link and seat_link.get("title"):
        seat_source = seat_link.get("title")
    elif seat_link and seat_link.find("img", alt=re.compile(r"Sedadlo č\.\s*\d+")):
        seat_source = seat_link.find("img").get("alt")
    else:
        seat_img = soup.find("img", alt=re.compile(r"Sedadlo č\.\s*\d+"))
        if seat_img:
            seat_source = seat_img.get("alt")
    seat_match = re.search(r"Sedadlo č\.\s*(\d+)", seat_source or text)

    member = {
        "psp_person_id": member_id,
        "full_name": full_name,
        "titles_prefix": None,
        "titles_suffix": None,
        "birth_date": parse_cz_date_to_iso(birth_match.group(1)) if birth_match else None,
        "electoral_region": electoral_region,
        "candidate_party": normalize_party_label(candidate_party),
        "profile_url": profile_url,
    }

    affiliations: list[dict] = []
    club_heading = soup.find(lambda t: t.name in ["h2", "h3"] and normalize_ws(t.get_text(" ")).lower() == "klub")
    if club_heading:
        ul = club_heading.find_next_sibling("ul")
        if ul:
            for li in ul.find_all("li"):
                li_text = normalize_ws(li.get_text(" "))
                club_name = normalize_party_label(re.sub(r",.*$", "", li_text))
                if not club_name:
                    continue
                date_match = re.search(r"od\s+(\d{1,2}\.\s*\d{1,2}\.\s*\d{4})", li_text)
                affiliations.append(
                    {
                        "member_psp_person_id": member_id,
                        "affiliation_type": "club",
                        "affiliation_name": club_name,
                        "valid_from": parse_cz_date_to_iso(date_match.group(1)) if date_match else None,
                        "valid_to": None,
                        "source_url": profile_url,
                    }
                )

    seat = None
    if seat_match:
        seat = {
            "member_psp_person_id": member_id,
            "seat_number": int(seat_match.group(1)),
            "valid_from": None,
            "valid_to": None,
            "source_url": profile_url,
        }

    return member, affiliations, seat


def scrape_member_roster(term_number: int, source_root_url: str) -> dict:
    base = source_root_url.rstrip("/")
    scraper = Scraper()
    members: dict[int, dict] = {}
    member_affiliations: list[dict] = []
    member_seats: list[dict] = []

    root = f"{urlparse(base).scheme}://{urlparse(base).netloc}"
    directory_url = f"{root}/sqw/snem.sqw?P1=0&P2=0"
    directory_html = scraper.fetch_html(directory_url)
    directory_soup = BeautifulSoup(directory_html, "html.parser")
    directory_members, organization_types, organizations, organization_memberships = extract_members_from_directory_table(
        directory_soup, directory_url, term_number
    )

    for member_id, directory_entry in directory_members.items():
        profile_url = directory_entry.get("profile_url") or f"{root}/sqw/detail.sqw?id={member_id}&o={term_number}&l=cz"
        member = {
            "psp_person_id": member_id,
            "full_name": directory_entry.get("full_name") or f"ID {member_id}",
            "titles_prefix": None,
            "titles_suffix": None,
            "birth_date": None,
            "electoral_region": directory_entry.get("electoral_region"),
            "candidate_party": None,
            "profile_url": profile_url,
        }
        affiliations: list[dict] = []
        seat = None

        try:
            member_html = scraper.fetch_html(profile_url)
        except Exception:
            member_html = ""
        if member_html:
            soup = BeautifulSoup(member_html, "html.parser")
            member, affiliations, seat = parse_member_profile(member_id, profile_url, soup)

        member = merge_member_directory_data(member, directory_entry)
        affiliations = ensure_directory_club_affiliation(
            affiliations,
            member_id,
            directory_entry.get("club_name"),
            directory_url,
        )

        members[member_id] = member
        member_affiliations.extend(affiliations)
        if seat:
            member_seats.append(seat)

    print(
        f"[scraper] member_roster_done members={len(members)} affiliations={len(member_affiliations)} seats={len(member_seats)}",
        flush=True,
    )

    return {
        "parser_version": PARSER_VERSION,
        "term": {
            "term_number": term_number,
            "label": f"PS {term_number}",
            "start_date": None,
            "end_date": None,
        },
        "session": {
            "session_number": 0,
            "status": "manual_member_scrape",
            "source_url": directory_url,
        },
        "session_days": [],
        "agenda_items": [],
        "day_agenda_refs": [],
        "speech_agenda_refs": [],
        "members": list(members.values()),
        "member_affiliations": member_affiliations,
        "member_seats": member_seats,
        "organization_types": organization_types,
        "organizations": organizations,
        "organization_functions": [],
        "member_organization_memberships": organization_memberships,
        "member_organization_functions": [],
        "utterances": [],
        "agenda_chunks": [],
        "votes": [],
        "vote_totals": [],
        "vote_ballots": [],
        "pages": scraper.pages,
    }


def collect_votes(
    scraper: "Scraper", term_number: int, session_number: int, base: str
) -> tuple[list[dict], list[dict], list[dict], dict[int, dict], list[dict], list[dict]]:
    vote_list_url = f"{urlparse(base).scheme}://{urlparse(base).netloc}/sqw/phlasa.sqw?o={term_number}&s={session_number}&pg=1"
    vote_list_html = scraper.fetch_html(vote_list_url)
    vote_list_soup = BeautifulSoup(vote_list_html, "html.parser")

    votes: list[dict] = []
    vote_totals: list[dict] = []
    vote_ballots: list[dict] = []
    agenda_items_by_anchor: dict[str, dict] = {}
    members: dict[int, dict] = {}
    member_affiliations: list[dict] = []

    for row in vote_list_soup.select("table tr"):
        cols = row.find_all("td")
        if len(cols) < 6:
            continue
        vote_link = cols[1].find("a", href=re.compile(r"hlasy\.sqw\?g=\d+"))
        if not vote_link:
            continue
        rollcall_url = urljoin(vote_list_url, vote_link.get("href", ""))
        g = parse_vote_g(rollcall_url)
        if g is None:
            continue

        vote_no = int(normalize_ws(vote_link.get_text()))
        agenda_number_raw = normalize_ws(cols[2].get_text(" "))
        agenda_number = int(agenda_number_raw) if agenda_number_raw.isdigit() else 0
        title = normalize_ws(cols[3].get_text(" "))
        voted_at = parse_cz_datetime_to_iso(normalize_ws(cols[4].get_text(" ")))
        result_label = normalize_ws(cols[5].get_text(" "))
        agenda_anchor = make_agenda_anchor(agenda_number, title)

        if agenda_anchor not in agenda_items_by_anchor:
            agenda_items_by_anchor[agenda_anchor] = {
                "agenda_number": agenda_number,
                "title": title,
                "is_procedural": agenda_number == 0,
                "source_anchor": agenda_anchor,
                "source_url": vote_list_url,
            }

        votes.append(
            {
                "psp_vote_id_g": g,
                "vote_number_in_session": vote_no,
                "agenda_source_anchor": agenda_anchor,
                "title": title,
                "title_raw": title,
                "voted_at": voted_at,
                "result_label": result_label,
                "result_passed": "přijat" in result_label.lower() or "schválen" in result_label.lower(),
                "source_vote_list_url": vote_list_url,
                "source_rollcall_url": rollcall_url,
            }
        )

        roll_html = scraper.fetch_html(rollcall_url)
        roll_soup = BeautifulSoup(roll_html, "html.parser")
        roll_text = normalize_ws(roll_soup.get_text(" "))
        present = re.search(r"Přítomno:\s*(\d+)", roll_text)
        needed = re.search(r"Je třeba:\s*(\d+)", roll_text)
        yes = re.search(r"Ano:\s*(\d+)", roll_text)
        no = re.search(r"Ne:\s*(\d+)", roll_text)
        abstain = re.search(r"Zdržel se:\s*(\d+)", roll_text)
        excused = re.search(r"Omluven:\s*(\d+)", roll_text)
        not_logged = re.search(r"Nepřihlášen:\s*(\d+)", roll_text)
        vote_totals.append(
            {
                "psp_vote_id_g": g,
                "present_count": int(present.group(1)) if present else None,
                "needed_count": int(needed.group(1)) if needed else None,
                "yes_count": int(yes.group(1)) if yes else None,
                "no_count": int(no.group(1)) if no else None,
                "abstain_count": int(abstain.group(1)) if abstain else None,
                "excused_count": int(excused.group(1)) if excused else None,
                "not_logged_count": int(not_logged.group(1)) if not_logged else None,
            }
        )

        for h2 in roll_soup.find_all("h2"):
            heading = normalize_ws(h2.get_text(" "))
            if "(" not in heading:
                continue
            club_name = normalize_party_label(heading.split("(")[0].strip())
            ul = h2.find_next_sibling("ul")
            if not ul:
                continue
            for li in ul.find_all("li"):
                li_text = normalize_ws(li.get_text(" "))
                m_code = re.match(r"^([ANZM0])\s+", li_text)
                ballot_code = m_code.group(1) if m_code else ""
                person_link = li.find("a", href=re.compile(r"detail\.sqw\?id=\d+"))
                if not person_link:
                    continue
                member_id = parse_psp_person_id(person_link.get("href", ""))
                if member_id is None:
                    continue
                member_name = normalize_ws(person_link.get_text(" "))
                members.setdefault(
                    member_id,
                    {
                        "psp_person_id": member_id,
                        "full_name": member_name,
                        "titles_prefix": None,
                        "titles_suffix": None,
                        "birth_date": None,
                        "electoral_region": None,
                        "candidate_party": club_name,
                        "profile_url": urljoin(vote_list_url, person_link.get("href", "")),
                    },
                )
                if club_name:
                    member_affiliations.append(
                        {
                            "member_psp_person_id": member_id,
                            "affiliation_type": "club",
                            "affiliation_name": club_name,
                            "valid_from": None,
                            "valid_to": None,
                            "source_url": rollcall_url,
                        }
                    )
                vote_ballots.append(
                    {
                        "psp_vote_id_g": g,
                        "member_psp_person_id": member_id,
                        "member_name": member_name,
                        "club_name_at_vote": club_name,
                        "ballot_code": ballot_code,
                        "ballot_label": li_text,
                        "source_url": rollcall_url,
                    }
                )

    return votes, vote_totals, vote_ballots, members, member_affiliations, list(agenda_items_by_anchor.values())


class Scraper:
    def __init__(self) -> None:
        self.session = requests.Session()
        self.pages: list[dict] = []
        self.fetch_count = 0

    def fetch_html(self, url: str) -> str:
        self.fetch_count += 1
        if self.fetch_count == 1 or self.fetch_count % 25 == 0:
            print(f"[scraper] fetched_attempt={self.fetch_count} url={url}", flush=True)
        resp = None
        last_exc: requests.RequestException | None = None
        for attempt in range(1, 4):
            try:
                resp = self.session.get(url, timeout=20)
                break
            except requests.RequestException as exc:
                last_exc = exc
                if attempt < 3:
                    time.sleep(attempt)
                    continue
                print(f"[scraper] fetch_error url={url} error={exc}", flush=True)
                self.pages.append(
                    {
                        "url": url,
                        "http_status": 0,
                        "content_hash": None,
                        "encoding": "cp1250",
                        "content_bytes": None,
                        "parse_status": "failed",
                        "parse_error": str(exc),
                    }
                )
                return ""
        if resp is None:
            print(f"[scraper] fetch_error url={url} error={last_exc}", flush=True)
            return ""

        content = resp.content
        parse_status = "ok"
        parse_error = None
        try:
            text = content.decode("cp1250", errors="replace")
        except Exception as exc:
            text = content.decode("utf-8", errors="replace")
            parse_status = "failed"
            parse_error = str(exc)

        self.pages.append(
            {
                "url": url,
                "http_status": resp.status_code,
                "content_hash": hashlib.sha256(content).hexdigest(),
                "encoding": "cp1250",
                "content_bytes": len(content),
                "parse_status": parse_status,
                "parse_error": parse_error,
            }
        )
        if resp.status_code >= 400:
            return ""
        return text


def find_base_stenprot_url(source_root_url: str) -> str:
    if "/eknih/" in source_root_url:
        return source_root_url.rstrip("/")
    return source_root_url.rstrip("/") + "/eknih/2025ps/stenprot"


def parse_session_boundary_timestamp(day_date: str | None, text: str, is_start: bool) -> str | None:
    if not day_date:
        return None
    pattern = r"Schůze zahájena v\s*(\d{1,2})\.(\d{2})\s*hodin" if is_start else r"Schůze skončila v\s*(\d{1,2})\.(\d{2})\s*hodin"
    match = re.search(pattern, text)
    if not match:
        return None
    hour = int(match.group(1))
    minute = int(match.group(2))
    return f"{day_date}T{hour:02d}:{minute:02d}:00"


def collect_session_day_structure(
    scraper: "Scraper", term_number: int, session_number: int, base: str
) -> tuple[str, str | None, str | None, list[dict], list[dict], list[dict], list[dict]]:
    session_url = f"{base}/{session_number:03d}schuz/index.htm"
    session_index_html = scraper.fetch_html(session_url)
    if not session_index_html:
        raise RuntimeError(f"Unable to fetch session page: {session_url}")
    session_soup = BeautifulSoup(session_index_html, "html.parser")

    day_links: list[str] = []
    for a in session_soup.select("a[href]"):
        href = a.get("href", "")
        if re.match(r"^\d+-\d+\.html$", href):
            day_links.append(urljoin(session_url, href))
    day_links = list(dict.fromkeys(day_links))

    session_days: list[dict] = []
    agenda_items_by_anchor: dict[str, dict] = {}
    day_agenda_refs: list[dict] = []
    speech_agenda_refs: list[dict] = []
    seen_speech_refs: set[tuple[str, str]] = set()
    session_started_at = None
    session_ended_at = None

    for day_order, day_url in enumerate(day_links, start=1):
        day_html = scraper.fetch_html(day_url)
        if not day_html:
            continue
        day_soup = BeautifulSoup(day_html, "html.parser")

        day_date = None
        h1 = day_soup.find("h1")
        if h1:
            match = re.search(r"(\d{1,2}\.\s*\w+\s*\d{4})", normalize_ws(h1.get_text(" ")))
            if match:
                day_date = parse_long_cz_date_to_iso(match.group(1))
        day_text = normalize_ws(day_soup.get_text(" "))
        day_started_at = parse_session_boundary_timestamp(day_date, day_text, True)
        day_ended_at = parse_session_boundary_timestamp(day_date, day_text, False)
        if day_started_at and (session_started_at is None or day_started_at < session_started_at):
            session_started_at = day_started_at
        if day_ended_at and (session_ended_at is None or day_ended_at > session_ended_at):
            session_ended_at = day_ended_at
        session_days.append({"source_url": day_url, "day_order": day_order, "day_date": day_date})

        main_content = day_soup.select_one("#main-content") or day_soup
        section_starts = [
            tag
            for tag in main_content.find_all("a", id=re.compile(r"^q\d+$"))
            if not normalize_ws(tag.get("href", ""))
        ]
        sequence_in_day = 0

        for idx, start in enumerate(section_starts):
            next_start = section_starts[idx + 1] if idx + 1 < len(section_starts) else None
            q_anchor = start.get("id", "")
            if not q_anchor:
                continue

            title = ""
            source_url = day_url
            speech_urls: list[str] = []
            node = start.next_sibling
            while node and node != next_start:
                if isinstance(node, Tag):
                    if node.name == "b" and not title:
                        title = normalize_ws(node.get_text(" "))
                    elif node.name == "div" and "media-links" in (node.get("class") or []):
                        chunk_link = node.find("a", href=True)
                        if chunk_link:
                            source_url = urljoin(day_url, chunk_link.get("href", ""))
                    elif node.name == "a":
                        href = node.get("href", "")
                        if re.fullmatch(r"#q\d+", href) and not title:
                            title = normalize_ws(node.get_text(" "))
                        elif re.search(r"s\d+\.htm(?:#r\d+)?$", href):
                            speech_urls.append(urljoin(day_url, href))
                node = node.next_sibling

            title = title or "Průběh schůze"
            number_match = re.match(r"^(\d+)\.\s*(.+)$", title)
            agenda_number = int(number_match.group(1)) if number_match else 0
            agenda_anchor = make_agenda_anchor(agenda_number, title)

            if agenda_anchor not in agenda_items_by_anchor:
                agenda_items_by_anchor[agenda_anchor] = {
                    "source_anchor": agenda_anchor,
                    "source_url": source_url,
                    "agenda_number": agenda_number,
                    "title": title,
                    "is_procedural": agenda_number == 0,
                }

            sequence_in_day += 1
            day_agenda_refs.append(
                {
                    "q_anchor": q_anchor,
                    "source_url": day_url,
                    "sequence_in_day": sequence_in_day,
                    "agenda_source_anchor": agenda_anchor,
                }
            )

            for speech_url in speech_urls:
                ref_key = (day_url, speech_url)
                if ref_key in seen_speech_refs:
                    continue
                seen_speech_refs.add(ref_key)
                speech_agenda_refs.append(
                    {
                        "day_url": day_url,
                        "source_speech_url": speech_url,
                        "agenda_source_anchor": agenda_anchor,
                    }
                )

    return (
        session_url,
        session_started_at,
        session_ended_at,
        session_days,
        list(agenda_items_by_anchor.values()),
        day_agenda_refs,
        speech_agenda_refs,
    )


def apply_vote_title_normalization(votes: list[dict], agenda_items: list[dict]) -> None:
    agenda_by_anchor = {item.get("source_anchor"): item for item in agenda_items if item.get("source_anchor")}
    for vote in votes:
        raw_title = normalize_ws(vote.get("title_raw") or vote.get("title") or "")
        anchor = vote.get("agenda_source_anchor")
        agenda_title = None
        if anchor in agenda_by_anchor:
            agenda_title = agenda_by_anchor[anchor].get("title")
        vote["title_raw"] = raw_title
        vote["title"] = normalize_vote_title(raw_title, agenda_title)


def scrape_session(term_number: int, session_number: int, source_root_url: str) -> dict:
    print(f"[scraper] start term={term_number} session={session_number}", flush=True)
    base = find_base_stenprot_url(source_root_url)
    scraper = Scraper()
    session_code = f"{session_number:03d}schuz"
    session_url = f"{base}/{session_code}/index.htm"
    session_index_html = scraper.fetch_html(session_url)
    if not session_index_html:
        raise RuntimeError(f"Unable to fetch session page: {session_url}")
    session_soup = BeautifulSoup(session_index_html, "html.parser")

    day_links: list[dict] = []
    agenda_items: list[dict] = []
    day_agenda_refs: list[dict] = []
    utterances: list[dict] = []
    agenda_chunks: list[dict] = []
    votes: list[dict] = []
    vote_totals: list[dict] = []
    vote_ballots: list[dict] = []
    members: dict[int, dict] = {}
    member_affiliations: list[dict] = []
    member_seats: list[dict] = []

    root = f"{urlparse(base).scheme}://{urlparse(base).netloc}"
    roster_url = f"{root}/sqw/hp.sqw?k=192"
    roster_html = scraper.fetch_html(roster_url)
    roster_soup = BeautifulSoup(roster_html, "html.parser")
    for member_id in extract_member_ids_from_roster(roster_soup):
        members.setdefault(member_id, {"psp_person_id": member_id})

    for a in session_soup.select("a[href]"):
        href = a.get("href", "")
        if re.match(r"^\d+-\d+\.html$", href):
            day_links.append({"url": urljoin(session_url, href), "label": normalize_ws(a.get_text())})

    agenda_seq = 0
    for p in session_soup.select("p"):
        links = p.select("a[href*='#q']")
        if not links:
            continue
        link = links[0]
        href = link.get("href", "")
        m = re.search(r"#(q\d+)$", href)
        if not m:
            continue
        q_anchor = m.group(1)
        agenda_number = None
        text = normalize_ws(p.get_text(" "))
        n = re.match(r"^(\d+)\.", text)
        if n:
            agenda_number = int(n.group(1))
        agenda_title = re.sub(r"^\d+\.\s*", "", text).strip()
        agenda_seq += 1
        agenda_items.append(
            {
                "source_anchor": q_anchor,
                "source_url": urljoin(session_url, href.split("#")[0]),
                "agenda_number": agenda_number,
                "title": agenda_title,
                "is_procedural": "procedurální" in agenda_title.lower(),
            }
        )
        day_agenda_refs.append(
            {
                "q_anchor": q_anchor,
                "source_url": urljoin(session_url, href.split("#")[0]),
                "sequence_in_day": agenda_seq,
                "agenda_source_anchor": q_anchor,
            }
        )

    day_dates_by_url: dict[str, str | None] = {}
    for day_order, day in enumerate(day_links, start=1):
        print(f"[scraper] parsing day={day_order}/{len(day_links)} url={day['url']}", flush=True)
        day_url = day["url"]
        day_html = scraper.fetch_html(day_url)
        day_soup = BeautifulSoup(day_html, "html.parser")
        day_date = None
        h1 = day_soup.find("h1")
        if h1:
            m = re.search(r"(\d{1,2}\.\s*\w+\s*\d{4})", normalize_ws(h1.get_text(" ")))
            if m:
                day_date = parse_long_cz_date_to_iso(m.group(1))
        day_dates_by_url[day_url] = day_date

        speech_links = []
        chunk_links = []
        for a in day_soup.select("a[href]"):
            href = a.get("href", "")
            abs_url = urljoin(day_url, href)
            if re.search(r"/s\d+\.htm", abs_url):
                speech_links.append(abs_url)
            elif "/bqbs/" in abs_url and abs_url.endswith(".htm"):
                chunk_links.append(abs_url)
        speech_links = sorted(set(speech_links))
        chunk_links = sorted(set(chunk_links))

        utterance_seq = 0
        for speech_url in speech_links:
            speech_html = scraper.fetch_html(speech_url)
            speech_soup = BeautifulSoup(speech_html, "html.parser")
            current_speaker_label: str | None = None
            current_speaker_role: str | None = None
            current_member_id: int | None = None
            for idx, p in enumerate(select_speech_paragraphs(speech_soup), start=1):
                text = normalize_ws(p.get_text(" "))
                if is_noise_utterance_text(text):
                    continue
                person_link = p.find("a", href=re.compile(r"detail\.sqw\?id=\d+"))
                speaker_label = None
                speaker_role = None
                member_id = None
                if person_link:
                    speaker_label = normalize_ws(person_link.get_text(" "))
                    speaker_role = "speaker"
                    member_id = parse_psp_person_id(person_link.get("href", ""))
                    current_speaker_label = speaker_label
                    current_speaker_role = speaker_role
                    current_member_id = member_id
                    # Remove inlined "Speaker Name:" prefix from text blocks.
                    text = re.sub(r"^[^:]{1,160}:\s*", "", text).strip()
                elif current_speaker_label or current_member_id:
                    speaker_label = current_speaker_label
                    speaker_role = current_speaker_role
                    member_id = current_member_id
                if not text:
                    continue
                utterance_seq += 1
                utterances.append(
                    {
                        "day_url": day_url,
                        "agenda_source_anchor": None,
                        "member_psp_person_id": member_id,
                        "speaker_label_raw": speaker_label,
                        "speaker_role_raw": speaker_role,
                        "utterance_seq": utterance_seq,
                        "text_raw": text,
                        "text_clean": normalize_ws(text),
                        "source_speech_url": speech_url,
                        "source_anchor": f"p{idx}",
                        "audio_url": None,
                        "video_ref": None,
                    }
                )
                if member_id and member_id not in members:
                    members[member_id] = {"psp_person_id": member_id}

        print(
            f"[scraper] day_done day={day_order} speeches={len(speech_links)} chunks={len(chunk_links)} utterances_total={len(utterances)}",
            flush=True,
        )

        for chunk_seq, chunk_url in enumerate(chunk_links, start=1):
            chunk_html = scraper.fetch_html(chunk_url)
            chunk_soup = BeautifulSoup(chunk_html, "html.parser")
            chunk_text = normalize_ws(" ".join([p.get_text(" ", strip=True) for p in chunk_soup.select("p")]))
            if chunk_text:
                agenda_chunks.append(
                    {
                        "day_url": day_url,
                        "agenda_source_anchor": None,
                        "chunk_seq": chunk_seq,
                        "text_raw": chunk_text,
                        "text_clean": normalize_ws(chunk_text),
                        "source_url": chunk_url,
                    }
                )

    scraped_votes, scraped_vote_totals, scraped_vote_ballots, vote_members, vote_member_affiliations, vote_agenda_items = collect_votes(
        scraper, term_number, session_number, base
    )
    votes.extend(scraped_votes)
    vote_totals.extend(scraped_vote_totals)
    vote_ballots.extend(scraped_vote_ballots)
    member_affiliations.extend(vote_member_affiliations)
    for agenda_item in vote_agenda_items:
        if not any(item.get("source_anchor") == agenda_item.get("source_anchor") for item in agenda_items):
            agenda_items.append(agenda_item)
    apply_vote_title_normalization(votes, agenda_items)
    for member_id, member in vote_members.items():
        members.setdefault(member_id, member)

    print(f"[scraper] votes_done votes={len(votes)} ballots={len(vote_ballots)}", flush=True)

    for member_id in list(members.keys()):
        profile_url = f"{root}/sqw/detail.sqw?id={member_id}&o={term_number}&l=cz"
        try:
            member_html = scraper.fetch_html(profile_url)
        except Exception:
            continue
        soup = BeautifulSoup(member_html, "html.parser")
        member, affiliations, seat = parse_member_profile(member_id, profile_url, soup)
        members[member_id] = member
        member_affiliations.extend(affiliations)
        if seat:
            member_seats.append(seat)

    print(
        f"[scraper] members_done members={len(members)} affiliations={len(member_affiliations)} seats={len(member_seats)}",
        flush=True,
    )

    session_record = {
        "session_number": session_number,
        "status": "known",
        "source_url": session_url,
    }

    session_days = []
    for i, day in enumerate(day_links, start=1):
        day_url = day["url"]
        parsed_day_date = day_dates_by_url.get(day_url)
        session_days.append({"source_url": day_url, "day_order": i, "day_date": parsed_day_date})

    return {
        "parser_version": PARSER_VERSION,
        "term": {
            "term_number": term_number,
            "label": f"PS {term_number}",
            "start_date": None,
            "end_date": None,
        },
        "session": session_record,
        "session_days": session_days,
        "agenda_items": agenda_items,
        "day_agenda_refs": day_agenda_refs,
        "speech_agenda_refs": [],
        "members": list(members.values()),
        "member_affiliations": member_affiliations,
        "member_seats": member_seats,
        "organization_types": [],
        "organizations": [],
        "organization_functions": [],
        "member_organization_memberships": [],
        "member_organization_functions": [],
        "utterances": utterances,
        "agenda_chunks": agenda_chunks,
        "votes": votes,
        "vote_totals": vote_totals,
        "vote_ballots": vote_ballots,
        "pages": scraper.pages,
    }


def scrape_session_votes(term_number: int, session_number: int, source_root_url: str) -> dict:
    base = find_base_stenprot_url(source_root_url)
    scraper = Scraper()
    session_url, session_started_at, session_ended_at, session_days, day_agenda_items, day_agenda_refs, speech_agenda_refs = collect_session_day_structure(
        scraper, term_number, session_number, base
    )

    votes, vote_totals, vote_ballots, members, member_affiliations, vote_agenda_items = collect_votes(
        scraper, term_number, session_number, base
    )

    agenda_items_by_anchor = {item["source_anchor"]: item for item in day_agenda_items}
    for item in vote_agenda_items:
        agenda_items_by_anchor.setdefault(item["source_anchor"], item)
    agenda_items = list(agenda_items_by_anchor.values())
    apply_vote_title_normalization(votes, agenda_items)

    return {
        "parser_version": PARSER_VERSION,
        "term": {
            "term_number": term_number,
            "label": f"PS {term_number}",
            "start_date": None,
            "end_date": None,
        },
        "session": {
            "session_number": session_number,
            "status": "known",
            "started_at": session_started_at,
            "ended_at": session_ended_at,
            "source_url": session_url,
        },
        "session_days": session_days,
        "agenda_items": agenda_items,
        "day_agenda_refs": day_agenda_refs,
        "speech_agenda_refs": speech_agenda_refs,
        "members": list(members.values()),
        "member_affiliations": member_affiliations,
        "member_seats": [],
        "organization_types": [],
        "organizations": [],
        "organization_functions": [],
        "member_organization_memberships": [],
        "member_organization_functions": [],
        "utterances": [],
        "agenda_chunks": [],
        "votes": votes,
        "vote_totals": vote_totals,
        "vote_ballots": vote_ballots,
        "pages": scraper.pages,
    }


def run_scaffold(input_dir: Path, out_dir: Path) -> dict:
    report = {
        "status": "completed",
        "rows_count": 1,
        "input_files": [p.name for p in input_dir.glob("*")],
        "notes": "Scaffold job contract output",
    }
    (out_dir / "report.json").write_text(json.dumps(report, indent=2), encoding="utf-8")
    return report


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--input", required=True)
    parser.add_argument("--output", required=True)
    args = parser.parse_args()

    input_dir = Path(args.input)
    out_dir = Path(args.output)
    out_dir.mkdir(parents=True, exist_ok=True)
    artifacts_dir = out_dir / "artifacts"
    artifacts_dir.mkdir(parents=True, exist_ok=True)

    input_json = input_dir / "input.json"
    if not input_json.exists():
        run_scaffold(input_dir, out_dir)
        return

    payload = json.loads(input_json.read_text(encoding="utf-8"))
    job_type = payload.get("job_type", "session_ingest")
    term_number = int(payload.get("term_number", 10))
    session_number = int(payload.get("session_number", 1))
    source_root_url = payload.get("source_root_url", "https://www.psp.cz/eknih/2025ps/stenprot")

    if job_type == "member_roster_scrape":
        dataset = scrape_member_roster(term_number, source_root_url)
    elif job_type == "session_votes_scrape":
        dataset = scrape_session_votes(term_number, session_number, source_root_url)
    else:
        dataset = scrape_session(term_number, session_number, source_root_url)
    dataset_path = artifacts_dir / "dataset.json"
    dataset_path.write_text(json.dumps(dataset, ensure_ascii=False, indent=2), encoding="utf-8")

    report = {
        "status": "completed",
        "parser_version": dataset["parser_version"],
        "session_number": session_number,
        "term_number": term_number,
        "counts": {
            "pages": len(dataset["pages"]),
            "days": len(dataset["session_days"]),
            "agenda_items": len(dataset["agenda_items"]),
            "members": len(dataset["members"]),
            "member_seats": len(dataset["member_seats"]),
            "utterances": len(dataset["utterances"]),
            "votes": len(dataset["votes"]),
            "vote_ballots": len(dataset["vote_ballots"]),
        },
        "dataset_path": str(dataset_path),
    }
    (out_dir / "report.json").write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8")
    print(
        f"[scraper] completed pages={report['counts']['pages']} utterances={report['counts']['utterances']} votes={report['counts']['votes']}",
        flush=True,
    )


if __name__ == "__main__":
    main()
