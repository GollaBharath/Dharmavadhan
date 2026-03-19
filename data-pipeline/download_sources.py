#!/usr/bin/env python3
"""
Phase 1, Step 1-3: Download all sacred text sources.

Sources:
  - Bhagavad Gita: vedicscriptures.github.io API (verse-by-verse, has Sanskrit + transliteration)
  - Ramayana: Ashutosh-Vijay/Valmiki_Ramayan_Dataset (JSON, MIT license)
  - Mahabharata: rahulnyk/mahabharata (Ganguli translation CSV per parva)
"""

import json
import time
import os
import re
import csv
import io
import urllib.request
import urllib.error
from pathlib import Path
from typing import Optional

RAW_DIR = Path(__file__).parent / "raw"
RAW_DIR.mkdir(exist_ok=True)

HEADERS = {"User-Agent": "Dharma-AI-Builder/1.0 (https://github.com/dharmaai)"}

# Bhagavad Gita: 18 chapters with verse counts
GITA_VERSE_COUNTS = [47, 72, 43, 42, 29, 47, 30, 28, 34, 42, 55, 20, 35, 27, 20, 24, 28, 78]


def fetch_url(url: str, retries: int = 3, delay: float = 1.0) -> Optional[str]:
    """Fetch URL with retries and polite delay."""
    for attempt in range(retries):
        try:
            req = urllib.request.Request(url, headers=HEADERS)
            with urllib.request.urlopen(req, timeout=60) as r:
                content = r.read().decode("utf-8", errors="replace")
                time.sleep(delay)
                return content
        except urllib.error.HTTPError as e:
            print(f"  HTTP {e.code} for {url} (attempt {attempt+1})")
        except Exception as e:
            print(f"  Error fetching {url}: {e} (attempt {attempt+1})")
        time.sleep(delay * (attempt + 1))
    return None


# ---------------------------------------------------------------------------
# 1. BHAGAVAD GITA
# ---------------------------------------------------------------------------

def download_bhagavad_gita() -> None:
    out_path = RAW_DIR / "gita_raw.json"
    if out_path.exists() and out_path.stat().st_size > 10_000:
        print(f"[Gita] Already downloaded ({out_path.stat().st_size:,} bytes). Skipping.")
        return

    print("[Gita] Downloading from vedicscriptures.github.io …")
    verses: list[dict] = []

    for chapter_num, max_verse in enumerate(GITA_VERSE_COUNTS, start=1):
        print(f"  Chapter {chapter_num:2d}/{len(GITA_VERSE_COUNTS)} ({max_verse} verses)…", end=" ", flush=True)
        chapter_verses = []
        for verse_num in range(1, max_verse + 1):
            url = f"https://vedicscriptures.github.io/slok/{chapter_num}/{verse_num}/"
            raw = fetch_url(url, delay=0.3)
            if not raw:
                print(f"\n  WARNING: Could not fetch Gita {chapter_num}.{verse_num}")
                continue
            try:
                data = json.loads(raw)
                entry = {
                    "chapter": chapter_num,
                    "verse": verse_num,
                    "sanskrit": data.get("slok", ""),
                    "transliteration": data.get("transliteration", ""),
                    "english": (data.get("prabhu", {}).get("et", "")
                                or data.get("siva", {}).get("et", "")
                                or data.get("tej", {}).get("ht", "")
                                or ""),
                    "context": (data.get("prabhu", {}).get("ec", "")
                                or ""),
                }
                chapter_verses.append(entry)
            except json.JSONDecodeError:
                print(f"\n  WARNING: Bad JSON for Gita {chapter_num}.{verse_num}")

        verses.extend(chapter_verses)
        print(f"✓ {len(chapter_verses)} verses")

    with open(out_path, "w", encoding="utf-8") as f:
        json.dump(verses, f, ensure_ascii=False, indent=2)
    print(f"[Gita] ✅ Saved {len(verses)} verses → {out_path}")


# ---------------------------------------------------------------------------
# 2. RAMAYANA — Ashutosh-Vijay/Valmiki_Ramayan_Dataset
# ---------------------------------------------------------------------------

RAMAYANA_JSON_URL = (
    "https://raw.githubusercontent.com/Ashutosh-Vijay/Valmiki_Ramayan_Dataset"
    "/main/data/Valmiki_Ramayan_Shlokas.json"
)

# We focus on these kandas (books) as specified in build phases
FOCUS_KANDAS = {"Ayodhya Kanda", "Aranya Kanda", "Yuddha Kanda", "Sundara Kanda", "Kishkindha Kanda"}

KANDA_SLUG = {
    "Ayodhya Kanda": "ayodhya",
    "Aranya Kanda": "aranya",
    "Yuddha Kanda": "yuddha",
    "Sundara Kanda": "sundara",
    "Kishkindha Kanda": "kishkindha",
    "Bala Kanda": "bala",
    "Uttara Kanda": "uttara",
}


def download_ramayana() -> None:
    out_path = RAW_DIR / "ramayana_raw.json"
    if out_path.exists() and out_path.stat().st_size > 50_000:
        print(f"[Ramayana] Already downloaded ({out_path.stat().st_size:,} bytes). Skipping.")
        return

    print("[Ramayana] Downloading from Ashutosh-Vijay/Valmiki_Ramayan_Dataset…")
    print("  (25MB JSON file — may take a moment)")

    raw = fetch_url(RAMAYANA_JSON_URL, retries=3, delay=0)
    if not raw:
        print("[Ramayana] ❌ Download failed.")
        return

    try:
        data = json.loads(raw)
    except json.JSONDecodeError as e:
        print(f"[Ramayana] ❌ JSON parse error: {e}")
        return

    # Inspect structure
    if isinstance(data, list):
        shlokas = data
    elif isinstance(data, dict):
        # Some datasets have {"shlokas": [...]} or similar
        shlokas = data.get("shlokas", data.get("data", list(data.values())[0] if data else []))
    else:
        print(f"[Ramayana] ❌ Unknown data format: {type(data)}")
        return

    print(f"  Total shlokas in dataset: {len(shlokas)}")
    if shlokas:
        print(f"  Sample entry keys: {list(shlokas[0].keys()) if isinstance(shlokas[0], dict) else type(shlokas[0])}")
        print(f"  Sample: {str(shlokas[0])[:200]}")

    # Filter to focus kandas + normalize
    output: list[dict] = []
    for shloka in shlokas:
        if not isinstance(shloka, dict):
            continue

        # Handle varying key names across datasets
        kanda = (shloka.get("kanda") or shloka.get("Kanda") or shloka.get("book") or "").strip()
        sarga = shloka.get("sarga") or shloka.get("Sarga") or shloka.get("chapter") or 0
        shloka_num = shloka.get("shloka") or shloka.get("verse") or shloka.get("id") or 0
        english = (shloka.get("translation") or shloka.get("english") or
                   shloka.get("Translation") or shloka.get("meaning") or "").strip()
        sanskrit = (shloka.get("shloka_text") or shloka.get("sanskrit") or
                    shloka.get("shloka") or "").strip()
        transliteration = (shloka.get("transliteration") or shloka.get("Transliteration") or "").strip()
        explanation = (shloka.get("explanation") or shloka.get("Explanation") or "").strip()

        # Normalize kanda name
        kanda_slug = KANDA_SLUG.get(kanda, kanda.lower().replace(" ", "_") if kanda else "unknown")

        output.append({
            "kanda": kanda_slug,
            "kanda_display": kanda,
            "sarga_index": int(sarga) if str(sarga).isdigit() else 0,
            "para_index": int(shloka_num) if str(shloka_num).isdigit() else 0,
            "text": english,
            "sanskrit": sanskrit,
            "transliteration": transliteration,
            "explanation": explanation,
        })

    # Filter: keep only focus kandas (or all if focus fails)
    focused = [s for s in output if s["kanda_display"] in FOCUS_KANDAS]
    if len(focused) < 100:
        print(f"  WARNING: Focus kanda filter yielded only {len(focused)} — using all kandas")
        focused = output

    with open(out_path, "w", encoding="utf-8") as f:
        json.dump(focused, f, ensure_ascii=False, indent=2)
    print(f"[Ramayana] ✅ Saved {len(focused)} shlokas → {out_path}")


# ---------------------------------------------------------------------------
# 3. MAHABHARATA — rahulnyk/mahabharata (Ganguli CSV per parva)
# ---------------------------------------------------------------------------

# Parva number → (slug, display_name)
# Books 3 (Vana), 5 (Udyoga), 12 (Shanti), 13 (Anushasana) per spec
MAHABHARATA_PARVA_BOOKS = {
    3: ("vana", "Vana Parva"),
    5: ("udyoga", "Udyoga Parva"),
    12: ("shanti", "Shanti Parva"),
    13: ("anushasana", "Anushasana Parva"),
}

MAHA_CSV_BASE = (
    "https://raw.githubusercontent.com/rahulnyk/mahabharata"
    "/main/data/km_ganguli_translation_{n}.csv"
)


def download_mahabharata() -> None:
    out_path = RAW_DIR / "mahabharata_raw.json"
    if out_path.exists() and out_path.stat().st_size > 50_000:
        print(f"[Mahabharata] Already downloaded ({out_path.stat().st_size:,} bytes). Skipping.")
        return

    print("[Mahabharata] Downloading from rahulnyk/mahabharata (Ganguli translation CSVs)…")
    all_sections: list[dict] = []

    for book_num, (parva_slug, parva_name) in MAHABHARATA_PARVA_BOOKS.items():
        url = MAHA_CSV_BASE.format(n=book_num)
        print(f"  Book {book_num} — {parva_name}…", end=" ", flush=True)

        raw = fetch_url(url, retries=3, delay=0.5)
        if not raw:
            print(f"❌ Failed")
            continue

        # Parse CSV — these files use pipe (|) delimiter
        try:
            reader = csv.DictReader(io.StringIO(raw), delimiter="|")
            rows = list(reader)
        except Exception as e:
            print(f"❌ CSV parse error: {e}")
            continue

        if not rows:
            print("❌ Empty CSV")
            continue

        # Log column names for first parva
        if book_num == list(MAHABHARATA_PARVA_BOOKS.keys())[0]:
            print(f"\n  Columns: {list(rows[0].keys())}")

        section_count = 0
        for i, row in enumerate(rows):
            # Columns: book_number, section, section_name, text, para_number, book_name, num_tokens, chunk_id
            text = (row.get("text") or row.get("Text") or "").strip()
            section_name = (row.get("section_name") or row.get("section") or str(i)).strip()

            if not text or len(text) < 50:
                continue

            all_sections.append({
                "parva": parva_slug,
                "parva_display": parva_name,
                "section_index": i,
                "para_index": 0,
                "section_name": section_name,
                "text": text,
            })
            section_count += 1

        print(f"✓ {section_count} text rows")

    with open(out_path, "w", encoding="utf-8") as f:
        json.dump(all_sections, f, ensure_ascii=False, indent=2)
    print(f"[Mahabharata] ✅ Saved {len(all_sections)} sections → {out_path}")


# ---------------------------------------------------------------------------
# MAIN
# ---------------------------------------------------------------------------

if __name__ == "__main__":
    print("=" * 60)
    print("Dharma AI — Phase 1: Download Sacred Text Sources")
    print("=" * 60)
    print()

    download_bhagavad_gita()
    print()
    download_ramayana()
    print()
    download_mahabharata()

    print()
    print("=" * 60)
    print("✅ All downloads complete. Run clean.py next.")
    print("=" * 60)
