#!/usr/bin/env python3
"""
Phase 1, Step 4: clean.py — Normalize, deduplicate, fix encoding.

Reads raw JSON files from data-pipeline/raw/
Writes cleaned data to data-pipeline/processed/
"""

import json
import re
import unicodedata
from pathlib import Path
from typing import Any, Optional

RAW_DIR = Path(__file__).parent / "raw"
PROCESSED_DIR = Path(__file__).parent / "processed"
PROCESSED_DIR.mkdir(exist_ok=True)


# ---------------------------------------------------------------------------
# Text cleaning utilities
# ---------------------------------------------------------------------------

def normalize_unicode(text: str) -> str:
    """Normalize Unicode, fix common encoding artifacts."""
    if not text:
        return ""
    # Normalize to NFC (composed form) — important for Devanagari
    text = unicodedata.normalize("NFC", text)
    # Fix common mojibake patterns
    replacements = {
        "\u00e2\u0080\u0099": "'",   # â€™ → '
        "\u00e2\u0080\u009c": '"',   # â€œ → "
        "\u00e2\u0080\u009d": '"',   # â€ → "
        "\u00e2\u0080\u0093": "–",   # â€" → –
        "\u00e2\u0080\u0094": "—",   # â€" → —
        "\u00e2\u0080\u00a6": "…",   # â€¦ → …
        "Ä€": "Ā", "Ä«": "ī", "Å«": "ū",  # common IAST fixes
    }
    for bad, good in replacements.items():
        text = text.replace(bad, good)
    # Normalize whitespace (preserve newlines in Sanskrit multiline)
    text = re.sub(r"[ \t]+", " ", text)
    text = re.sub(r"\n{3,}", "\n\n", text)
    return text.strip()


def clean_html_artifacts(text: str) -> str:
    """Remove any remaining HTML entities or tags."""
    if not text:
        return ""
    # HTML entities
    entities = {
        "&amp;": "&", "&lt;": "<", "&gt;": ">",
        "&quot;": '"', "&#39;": "'", "&nbsp;": " ",
        "&mdash;": "—", "&ndash;": "–", "&hellip;": "…",
        "&rsquo;": "'", "&lsquo;": "'", "&ldquo;": '"', "&rdquo;": '"',
    }
    for ent, char in entities.items():
        text = text.replace(ent, char)
    # Remove any leftover HTML tags
    text = re.sub(r"<[^>]+>", "", text)
    return text.strip()


def clean_verse_text(text: str) -> str:
    """Full cleaning pipeline for a single text field."""
    text = clean_html_artifacts(text)
    text = normalize_unicode(text)
    # Remove embedded verse number patterns like "||1-1||" or "(1.1)"
    text = re.sub(r"\|\|\d+[-\.]\d+\|\|", "", text)
    text = re.sub(r"\(\d+\.\d+\)", "", text)
    # Remove purely numeric lines or fragments
    text = re.sub(r"^\d+\s*$", "", text, flags=re.MULTILINE)
    # Collapse multiple spaces again after substitutions
    text = re.sub(r"[ \t]+", " ", text)
    return text.strip()


def is_genealogy_or_filler(text: str) -> bool:
    """
    Flag chunks that are purely genealogy lists or names with no wisdom content.
    Returns True if chunk should be skipped.
    """
    if not text or len(text) < 50:
        return True
    lower = text.lower()

    # Skip if it's mostly proper names (capitalized words) with connector words
    words = text.split()
    if len(words) < 10:
        return True

    # Patterns indicating name-list genealogy
    genealogy_patterns = [
        r"^[\w\s,;]+ (begat|son of|daughter of|born of|wife of|father of) ",
        r"(and his sons|and their sons|and the sons of)",
    ]
    for pat in genealogy_patterns:
        if re.search(pat, lower):
            return True

    # Too many proper nouns relative to content words
    capitalized = sum(1 for w in words if w[0].isupper() and len(w) > 1)
    if capitalized / max(len(words), 1) > 0.7:
        return True

    return False


# ---------------------------------------------------------------------------
# Clean Bhagavad Gita
# ---------------------------------------------------------------------------

def clean_gita() -> list[dict]:
    in_path = RAW_DIR / "gita_raw.json"
    if not in_path.exists():
        print("[Clean Gita] raw/gita_raw.json not found. Run download_sources.py first.")
        return []

    with open(in_path, encoding="utf-8") as f:
        raw_verses: list[dict] = json.load(f)

    cleaned: list[dict] = []
    skipped = 0

    for v in raw_verses:
        sanskrit = clean_verse_text(v.get("sanskrit", ""))
        transliteration = clean_verse_text(v.get("transliteration", ""))
        english = clean_verse_text(v.get("english", ""))
        context = clean_verse_text(v.get("context", ""))

        # Must have at least English text
        if not english or len(english) < 20:
            skipped += 1
            continue

        cleaned.append({
            "chapter": v["chapter"],
            "verse": v["verse"],
            "sanskrit": sanskrit,
            "transliteration": transliteration,
            "english": english,
            "context": context[:1000] if context else "",  # cap context length
        })

    print(f"[Clean Gita] {len(raw_verses)} raw → {len(cleaned)} clean ({skipped} skipped)")
    return cleaned


# ---------------------------------------------------------------------------
# Clean Ramayana
# ---------------------------------------------------------------------------

RAMAYANA_BOILERPLATE = [
    "sacred texts", "copyright", "all rights reserved",
    "next chapter", "previous chapter", "back to index",
    "sacred-texts.com", "esoteric", "return to", "buy this book",
]


def clean_sacred_texts_para(para: dict) -> Optional[str]:
    """Clean a single raw paragraph dict from Ramayana/Mahabharata."""
    text = para.get("text", "")
    text = clean_html_artifacts(text)
    text = normalize_unicode(text)

    # Skip boilerplate
    lower = text.lower()
    for bp in RAMAYANA_BOILERPLATE:
        if bp in lower:
            return None

    # Skip very short or genealogy-like
    if is_genealogy_or_filler(text):
        return None

    # Remove footnote markers like [1], [2]
    text = re.sub(r"\[\d+\]", "", text)
    # Remove page markers like "p. 123" at start/end
    text = re.sub(r"^\s*p\.\s*\d+\s*", "", text)
    text = re.sub(r"\s*p\.\s*\d+\s*$", "", text)
    text = re.sub(r"[ \t]+", " ", text).strip()

    if len(text) < 100:
        return None
    return text


def clean_ramayana() -> list[dict]:
    in_path = RAW_DIR / "ramayana_raw.json"
    if not in_path.exists():
        print("[Clean Ramayana] raw/ramayana_raw.json not found. Run download_sources.py first.")
        return []

    with open(in_path, encoding="utf-8") as f:
        raw_shlokas: list[dict] = json.load(f)

    cleaned: list[dict] = []
    skipped = 0

    for shloka in raw_shlokas:
        # The Ashutosh-Vijay dataset has: kanda, kanda_display, sarga_index, para_index,
        # text (English translation), sanskrit, transliteration, explanation
        english = shloka.get("text", "")
        english = clean_verse_text(english)
        if not english or len(english.split()) < 8:
            skipped += 1
            continue

        sanskrit = clean_verse_text(shloka.get("sanskrit", ""))
        transliteration = clean_verse_text(shloka.get("transliteration", ""))
        explanation = clean_verse_text(shloka.get("explanation", ""))

        # Skip filler or genealogy-like content
        if is_genealogy_or_filler(english):
            skipped += 1
            continue

        cleaned.append({
            "kanda": shloka.get("kanda", "unknown"),
            "kanda_display": shloka.get("kanda_display", ""),
            "sarga_index": shloka.get("sarga_index", 0),
            "para_index": shloka.get("para_index", 0),
            "text": english,
            "sanskrit": sanskrit,
            "transliteration": transliteration,
            "explanation": explanation[:500] if explanation else "",
        })

    # Deduplicate by English text content
    seen: set[str] = set()
    deduped: list[dict] = []
    for entry in cleaned:
        key = entry["text"][:200]
        if key not in seen:
            seen.add(key)
            deduped.append(entry)

    print(f"[Clean Ramayana] {len(raw_shlokas)} raw → {len(cleaned)} clean → {len(deduped)} deduped ({skipped} skipped)")
    return deduped


# ---------------------------------------------------------------------------
# Clean Mahabharata
# ---------------------------------------------------------------------------

def clean_mahabharata() -> list[dict]:
    in_path = RAW_DIR / "mahabharata_raw.json"
    if not in_path.exists():
        print("[Clean Mahabharata] raw/mahabharata_raw.json not found. Run download_sources.py first.")
        return []

    with open(in_path, encoding="utf-8") as f:
        raw_sections: list[dict] = json.load(f)

    cleaned: list[dict] = []
    skipped = 0

    for section in raw_sections:
        # rahulnyk/mahabharata dataset: parva, section_index, para_index, section_name, text
        text = section.get("text", "")
        text = clean_verse_text(text)

        if not text or len(text.split()) < 20:
            skipped += 1
            continue

        # Skip boilerplate ("The Mahabharata", index pages, etc.)
        lower = text.lower()
        if any(bp in lower for bp in ["sacred texts", "copyright", "all rights reserved",
                                       "next chapter", "previous chapter", "back to index"]):
            skipped += 1
            continue

        cleaned.append({
            "parva": section["parva"],
            "parva_display": section.get("parva_display", ""),
            "section_index": section.get("section_index", 0),
            "para_index": section.get("para_index", 0),
            "section_name": section.get("section_name", ""),
            "text": text,
        })

    # Deduplicate
    seen: set[str] = set()
    deduped: list[dict] = []
    for entry in cleaned:
        key = entry["text"][:200]
        if key not in seen:
            seen.add(key)
            deduped.append(entry)

    print(f"[Clean Mahabharata] {len(raw_sections)} raw → {len(cleaned)} clean → {len(deduped)} deduped ({skipped} skipped)")
    return deduped


# ---------------------------------------------------------------------------
# MAIN
# ---------------------------------------------------------------------------

if __name__ == "__main__":
    print("=" * 60)
    print("Dharma AI — Phase 1: Cleaning Sacred Texts")
    print("=" * 60)

    gita = clean_gita()
    rama = clean_ramayana()
    maha = clean_mahabharata()

    # Save cleaned versions
    if gita:
        out = PROCESSED_DIR / "gita_clean.json"
        with open(out, "w", encoding="utf-8") as f:
            json.dump(gita, f, ensure_ascii=False, indent=2)
        print(f"[Save] {len(gita)} Gita verses → {out}")

    if rama:
        out = PROCESSED_DIR / "ramayana_clean.json"
        with open(out, "w", encoding="utf-8") as f:
            json.dump(rama, f, ensure_ascii=False, indent=2)
        print(f"[Save] {len(rama)} Ramayana paragraphs → {out}")

    if maha:
        out = PROCESSED_DIR / "mahabharata_clean.json"
        with open(out, "w", encoding="utf-8") as f:
            json.dump(maha, f, ensure_ascii=False, indent=2)
        print(f"[Save] {len(maha)} Mahabharata paragraphs → {out}")

    total = len(gita) + len(rama) + len(maha)
    print(f"\n✅ Total cleaned items: {total}")
    print("Next: Run chunk.py")
