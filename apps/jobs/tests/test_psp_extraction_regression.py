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
