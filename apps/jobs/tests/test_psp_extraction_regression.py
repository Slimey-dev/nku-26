from pathlib import Path
import importlib.util

from bs4 import BeautifulSoup


ANALYSIS_PATH = Path(__file__).resolve().parents[1] / "src" / "analysis.py"
ANALYSIS_SPEC = importlib.util.spec_from_file_location("analysis_module", ANALYSIS_PATH)
assert ANALYSIS_SPEC and ANALYSIS_SPEC.loader
ANALYSIS_MODULE = importlib.util.module_from_spec(ANALYSIS_SPEC)
ANALYSIS_SPEC.loader.exec_module(ANALYSIS_MODULE)


def test_footer_and_nav_noise_not_extracted_as_utterances() -> None:
    fixture = Path(__file__).parent / "fixtures" / "speech_page_with_footer_noise.html"
    soup = BeautifulSoup(fixture.read_text(encoding="utf-8"), "html.parser")

    utterances = [
        ANALYSIS_MODULE.normalize_ws(p.get_text(" "))
        for p in ANALYSIS_MODULE.select_speech_paragraphs(soup)
        if not ANALYSIS_MODULE.is_noise_utterance_text(ANALYSIS_MODULE.normalize_ws(p.get_text(" ")))
    ]

    assert any("Vazene kolegyne a kolegove." in text for text in utterances)
    assert "Dekuji vam za pozornost." in utterances

    assert "Nahoru Dalsi" not in utterances
    assert "YouTube" not in utterances
    assert "Facebook" not in utterances
    assert "Twitter" not in utterances
    assert "Instagram" not in utterances
    assert "English" not in utterances


def test_extractor_keeps_speech_without_align_and_skips_no_print_nav() -> None:
    fixture = Path(__file__).parent / "fixtures" / "speech_page_without_align_attrs.html"
    soup = BeautifulSoup(fixture.read_text(encoding="utf-8"), "html.parser")

    utterances = [
        ANALYSIS_MODULE.normalize_ws(p.get_text(" "))
        for p in ANALYSIS_MODULE.select_speech_paragraphs(soup)
        if not ANALYSIS_MODULE.is_noise_utterance_text(ANALYSIS_MODULE.normalize_ws(p.get_text(" ")))
    ]

    assert len(utterances) == 2
    assert any("Vazene kolegyne, vazeni kolegove." in text for text in utterances)
    assert "Toto je pokracovani projevu." in utterances
    assert all("Top Next" not in text for text in utterances)


def test_extract_member_ids_from_roster_page() -> None:
        html = """
        <html><body>
            <a href="/sqw/detail.sqw?id=6074">Petr Fiala</a>
            <a href="/sqw/detail.sqw?id=6150">Andrej Babiš</a>
            <a href="/sqw/hp.sqw?k=1003">Zasedací pořádek</a>
        </body></html>
        """
        soup = BeautifulSoup(html, "html.parser")

        member_ids = ANALYSIS_MODULE.extract_member_ids_from_roster(soup)

        assert member_ids == [6074, 6150]


def test_parse_member_profile_extracts_region_candidate_club_and_seat() -> None:
        html = """
        <html><body>
            <h1>Prof. PhDr. Petr Fiala, Ph.D., LL.M.</h1>
            <div>
                Narozen: 1. 9. 1964
                Volební kraj: Jihomoravský
                Zvolen na kandidátce: SPOLU, navrhovatel ODS
            </div>
            <h2>Klub</h2>
            <ul>
                <li>Poslanecký klub ODS, člen od 8. 10. 2025</li>
            </ul>
            <div>Místo ve Sněmovně <a href="/sqw/hp.sqw?k=1003">Sedadlo č. 126</a></div>
        </body></html>
        """
        soup = BeautifulSoup(html, "html.parser")

        member, affiliations, seat = ANALYSIS_MODULE.parse_member_profile(
                6074,
                "https://www.psp.cz/sqw/detail.sqw?id=6074&o=10&l=cz",
                soup,
        )

        assert member["electoral_region"] == "Jihomoravský"
        assert member["candidate_party"] == "SPOLU, navrhovatel ODS"
        assert affiliations == [
                {
                        "member_psp_person_id": 6074,
                        "affiliation_type": "club",
                        "affiliation_name": "ODS",
                        "valid_from": "2025-10-08",
                        "valid_to": None,
                        "source_url": "https://www.psp.cz/sqw/detail.sqw?id=6074&o=10&l=cz",
                }
        ]
        assert seat == {
                "member_psp_person_id": 6074,
                "seat_number": 126,
                "valid_from": None,
                "valid_to": None,
                "source_url": "https://www.psp.cz/sqw/detail.sqw?id=6074&o=10&l=cz",
        }


def test_extract_members_from_directory_table_uses_a_to_z_member_rows() -> None:
        html = """
        <html><body>
            <table>
                <tr>
                    <th>Jméno</th>
                    <th>Volební kraj</th>
                    <th>Klub</th>
                </tr>
                <tr>
                    <th><a href="detail.sqw?id=6105">Tomio Okamura</a></th>
                    <td>Středočeský</td>
                    <td>SPD</td>
                    <td>ORGV</td>
                    <td></td>
                    <td></td>
                </tr>
                <tr>
                    <th><a href="detail.sqw?id=6769">Hayato Okamura</a></th>
                    <td>Hlavní město Praha</td>
                    <td>KDU-ČSL</td>
                    <td>PV , ZAV</td>
                    <td>SKHH</td>
                    <td></td>
                </tr>
            </table>
        </body></html>
        """
        soup = BeautifulSoup(html, "html.parser")

        members = ANALYSIS_MODULE.extract_members_from_directory_table(soup, "https://www.psp.cz/sqw/snem.sqw?P1=0&P2=0")

        assert members[6105] == {
            "psp_person_id": 6105,
            "full_name": "Tomio Okamura",
            "electoral_region": "Středočeský",
            "club_name": "SPD",
            "profile_url": "https://www.psp.cz/sqw/detail.sqw?id=6105",
        }
        assert members[6769]["electoral_region"] == "Hlavní město Praha"
        assert members[6769]["club_name"] == "KDU-ČSL"
