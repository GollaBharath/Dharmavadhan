#!/usr/bin/env python3
"""
Phase 1, Step 5: chunk.py — Convert cleaned data into structured RAG chunks.

Chunk schema (matches 02_BUILD_PHASES.md):
{
  "id": "gita-2-47",
  "source": "Bhagavad Gita",
  "book": "Bhagavad Gita",
  "chapter": 2,
  "verse": 47,
  "sanskrit": "...",
  "transliteration": "...",
  "english": "...",
  "themes": [],
  "context": "...",
  "life_application": "...",
  "text_for_embedding": "..."  ← concatenated field used for embedding
}
"""

import json
import re
from pathlib import Path
from typing import Optional

PROCESSED_DIR = Path(__file__).parent / "processed"
PROCESSED_DIR.mkdir(exist_ok=True)


# ---------------------------------------------------------------------------
# Chapter context summaries for Gita (used in life_application field)
# ---------------------------------------------------------------------------

GITA_CHAPTER_CONTEXTS = {
    1: ("Arjuna's grief and confusion on the battlefield of Kurukshetra, facing his kinsmen.",
        "When paralyzed by fear or grief at the start of a difficult challenge."),
    2: ("Krishna begins teaching Arjuna about the eternal soul (Atman) and the nature of duty.",
        "When facing death, impermanence, or the need to understand one's duty."),
    3: ("Krishna teaches about Karma Yoga — performing actions without attachment to results.",
        "When burdened by work, responsibilities, or questions about whether to act or renounce."),
    4: ("Knowledge of the eternal divine, the nature of action, and wisdom (Jnana).",
        "When seeking deeper understanding of God, action, and the nature of reality."),
    5: ("The path of renunciation versus the path of action — both lead to liberation.",
        "When torn between worldly duties and spiritual practice."),
    6: ("Dhyana Yoga — the practice of meditation and mental discipline.",
        "When the mind is restless, scattered, or one needs to cultivate inner stillness."),
    7: ("Knowledge and wisdom — knowing God directly through devotion and understanding.",
        "When seeking to know the divine nature or feeling spiritually disconnected."),
    8: ("The imperishable Brahman, the nature of the universe, and liberation at death.",
        "When contemplating death, the afterlife, or the ultimate nature of existence."),
    9: ("The royal secret — the supreme knowledge of devotion (Bhakti Yoga).",
        "When the heart longs for a direct, loving relationship with God."),
    10: ("The divine manifestations (Vibhutis) — how God is present in all excellence.",
        "When seeking to see the divine in the world and in everyday life."),
    11: ("Arjuna's vision of Krishna's universal cosmic form (Vishwarupa Darshana).",
        "When contemplating the vastness of the divine or feeling overwhelmed by existence."),
    12: ("Bhakti Yoga — the path of devotion as the highest and most direct path.",
        "When feeling the need for love, surrender, and devotion in spiritual practice."),
    13: ("The field (body/world) and the knower of the field (consciousness/self).",
        "When seeking to understand the relationship between self, body, and consciousness."),
    14: ("The three Gunas (Sattva, Rajas, Tamas) and how they bind the soul.",
        "When trying to understand personality, behavior patterns, and how to rise above them."),
    15: ("The eternal Ashvattha tree of existence and the supreme Person (Purushottama).",
        "When seeking ultimate wisdom and longing to transcend material existence."),
    16: ("Divine versus demonic qualities — clarity on what leads to liberation or bondage.",
        "When discerning right from wrong, or recognizing negative patterns in oneself."),
    17: ("Three kinds of faith — sattvic, rajasic, and tamasic devotion and practice.",
        "When examining the quality and purity of one's faith and spiritual practice."),
    18: ("The conclusion — final teachings on renunciation, duty, devotion, and liberation.",
        "When making a major life decision, or seeking final wisdom on how to live."),
}


# ---------------------------------------------------------------------------
# Chunk the Bhagavad Gita (1 verse = 1 chunk)
# ---------------------------------------------------------------------------

def chunk_gita(clean_verses: list[dict]) -> list[dict]:
    chunks: list[dict] = []
    for v in clean_verses:
        ch = v["chapter"]
        vs = v["verse"]
        chapter_ctx, life_app = GITA_CHAPTER_CONTEXTS.get(ch, ("", ""))

        # Build context string
        context = v.get("context", "") or chapter_ctx

        # text_for_embedding: what we'll embed for similarity search
        # Combine English + key metadata for richer semantic matching
        text_parts = [v["english"]]
        if v.get("transliteration"):
            text_parts.append(v["transliteration"])
        if context:
            text_parts.append(context[:300])

        chunk = {
            "id": f"gita-{ch}-{vs}",
            "source": "Bhagavad Gita",
            "book": "Bhagavad Gita",
            "chapter": ch,
            "verse": vs,
            "sanskrit": v.get("sanskrit", ""),
            "transliteration": v.get("transliteration", ""),
            "english": v["english"],
            "themes": [],  # filled by tag.py
            "context": context[:500] if context else chapter_ctx,
            "life_application": life_app,
            "text_for_embedding": " ".join(text_parts),
        }
        chunks.append(chunk)
    return chunks


# ---------------------------------------------------------------------------
# Kanda/Parva display names
# ---------------------------------------------------------------------------

RAMAYANA_KANDA_NAMES = {
    "bala": "Bala Kanda",
    "ayodhya": "Ayodhya Kanda",
    "aranya": "Aranya Kanda",
    "kishkindha": "Kishkindha Kanda",
    "sundara": "Sundara Kanda",
    "yuddha": "Yuddha Kanda",
}

MAHABHARATA_PARVA_NAMES = {
    "shanti": "Shanti Parva",
    "vana": "Vana Parva",
    "udyoga": "Udyoga Parva",
    "anushasana": "Anushasana Parva",
}


# ---------------------------------------------------------------------------
# Chunk Ramayana & Mahabharata (paragraph merging → 150-300 word chunks)
# ---------------------------------------------------------------------------

MIN_WORDS = 100
MAX_WORDS = 300


def word_count(text: str) -> int:
    return len(text.split())


def merge_paragraphs_into_chunks(
    paragraphs: list[str],
    source_label: str,
    kanda_or_parva: str,
    id_prefix: str,
    display_name: str,
) -> list[dict]:
    """
    Merge consecutive paragraphs into chunks of 150–300 words.
    Tries not to split mid-sentence.
    """
    chunks: list[dict] = []
    buffer: list[str] = []
    buffer_words = 0
    chunk_num = 0

    def flush_buffer() -> None:
        nonlocal chunk_num, buffer, buffer_words
        if not buffer:
            return
        text = " ".join(buffer)
        if word_count(text) < 30:  # too small, discard
            buffer = []
            buffer_words = 0
            return
        chunk_num += 1
        chunk = {
            "id": f"{id_prefix}-{chunk_num}",
            "source": source_label,
            "book": source_label,
            "chapter": None,
            "verse": None,
            "kanda_or_parva": kanda_or_parva,
            "display_section": display_name,
            "sanskrit": "",
            "transliteration": "",
            "english": text,
            "themes": [],  # filled by tag.py
            "context": f"From the {display_name} of the {source_label}.",
            "life_application": "",
            "text_for_embedding": text,
        }
        chunks.append(chunk)
        buffer = []
        buffer_words = 0

    for para in paragraphs:
        wc = word_count(para)
        if wc > MAX_WORDS:
            # Large paragraph: flush current buffer and split this para
            flush_buffer()
            # Split at sentence boundaries
            sentences = re.split(r"(?<=[.!?])\s+", para)
            sub_buf: list[str] = []
            sub_wc = 0
            for sent in sentences:
                swc = word_count(sent)
                if sub_wc + swc > MAX_WORDS and sub_buf:
                    buffer = sub_buf
                    buffer_words = sub_wc
                    flush_buffer()
                    sub_buf = [sent]
                    sub_wc = swc
                else:
                    sub_buf.append(sent)
                    sub_wc += swc
            if sub_buf:
                buffer = sub_buf
                buffer_words = sub_wc
                flush_buffer()
        else:
            if buffer_words + wc > MAX_WORDS and buffer_words >= MIN_WORDS:
                flush_buffer()
            buffer.append(para)
            buffer_words += wc

    flush_buffer()
    return chunks


def chunk_ramayana(clean_shlokas: list[dict]) -> list[dict]:
    """
    Each Ramayana shloka from Ashutosh-Vijay dataset is already a meaningful unit.
    We treat each shloka as one chunk (similar to Gita verses).
    For very short shlokas (< 30 words), we merge them with the next.
    """
    all_chunks: list[dict] = []

    # Group by kanda
    by_kanda: dict[str, list[dict]] = {}
    for s in clean_shlokas:
        kanda = s.get("kanda", "unknown")
        by_kanda.setdefault(kanda, []).append(s)

    for kanda, shlokas in by_kanda.items():
        display = RAMAYANA_KANDA_NAMES.get(kanda, kanda.replace("_", " ").title())
        chunk_num = 0
        buffer_text: list[str] = []
        buffer_words = 0
        buffer_meta: dict = {}

        def flush_rama_buffer() -> None:
            nonlocal chunk_num, buffer_text, buffer_words, buffer_meta
            if not buffer_text:
                return
            text = " ".join(buffer_text)
            if len(text.split()) < 15:
                buffer_text = []
                buffer_words = 0
                return
            chunk_num += 1
            all_chunks.append({
                "id": f"ramayana-{kanda}-{chunk_num}",
                "source": "Ramayana",
                "book": "Ramayana",
                "chapter": buffer_meta.get("sarga_index"),
                "verse": buffer_meta.get("para_index"),
                "kanda_or_parva": kanda,
                "display_section": display,
                "sanskrit": buffer_meta.get("sanskrit", ""),
                "transliteration": buffer_meta.get("transliteration", ""),
                "english": text,
                "themes": [],
                "context": f"From the {display} of the Valmiki Ramayana.",
                "life_application": "",
                "text_for_embedding": text +
                    (f" {buffer_meta.get('explanation', '')}" if buffer_meta.get("explanation") else ""),
            })
            buffer_text = []
            buffer_words = 0
            buffer_meta = {}

        for shloka in shlokas:
            eng = shloka.get("text", "")
            wc = len(eng.split())
            if buffer_words + wc > MAX_WORDS and buffer_words >= MIN_WORDS:
                flush_rama_buffer()
            if not buffer_meta:
                buffer_meta = shloka
            buffer_text.append(eng)
            buffer_words += wc

        flush_rama_buffer()
        print(f"  [Chunk Ramayana] {kanda}: {len(shlokas)} shlokas → {chunk_num} chunks")

    return all_chunks


def chunk_mahabharata(clean_paras: list[dict]) -> list[dict]:
    all_chunks: list[dict] = []

    # Group by parva
    parvas: dict[str, list[str]] = {}
    for para in clean_paras:
        parva = para["parva"]
        parvas.setdefault(parva, []).append(para["text"])

    for parva, texts in parvas.items():
        display = MAHABHARATA_PARVA_NAMES.get(parva, parva.title())
        chunks = merge_paragraphs_into_chunks(
            paragraphs=texts,
            source_label="Mahabharata",
            kanda_or_parva=parva,
            id_prefix=f"mahabharata-{parva}",
            display_name=display,
        )
        all_chunks.extend(chunks)
        print(f"  [Chunk Mahabharata] {parva}: {len(texts)} paras → {len(chunks)} chunks")

    return all_chunks


# ---------------------------------------------------------------------------
# MAIN
# ---------------------------------------------------------------------------

if __name__ == "__main__":
    print("=" * 60)
    print("Dharma AI — Phase 1: Chunking Sacred Texts")
    print("=" * 60)

    total_chunks = 0

    # Gita
    gita_clean_path = PROCESSED_DIR / "gita_clean.json"
    if gita_clean_path.exists():
        with open(gita_clean_path, encoding="utf-8") as f:
            gita_clean = json.load(f)
        gita_chunks = chunk_gita(gita_clean)
        out = PROCESSED_DIR / "gita_chunks.json"
        with open(out, "w", encoding="utf-8") as f:
            json.dump(gita_chunks, f, ensure_ascii=False, indent=2)
        print(f"[Gita] {len(gita_clean)} verses → {len(gita_chunks)} chunks → {out}")
        total_chunks += len(gita_chunks)
    else:
        print("[Gita] gita_clean.json not found. Run clean.py first.")

    print()

    # Ramayana
    rama_clean_path = PROCESSED_DIR / "ramayana_clean.json"
    if rama_clean_path.exists():
        with open(rama_clean_path, encoding="utf-8") as f:
            rama_clean = json.load(f)
        rama_chunks = chunk_ramayana(rama_clean)
        out = PROCESSED_DIR / "ramayana_chunks.json"
        with open(out, "w", encoding="utf-8") as f:
            json.dump(rama_chunks, f, ensure_ascii=False, indent=2)
        print(f"[Ramayana] {len(rama_clean)} paras → {len(rama_chunks)} chunks → {out}")
        total_chunks += len(rama_chunks)
    else:
        print("[Ramayana] ramayana_clean.json not found. Run clean.py first.")

    print()

    # Mahabharata
    maha_clean_path = PROCESSED_DIR / "mahabharata_clean.json"
    if maha_clean_path.exists():
        with open(maha_clean_path, encoding="utf-8") as f:
            maha_clean = json.load(f)
        maha_chunks = chunk_mahabharata(maha_clean)
        out = PROCESSED_DIR / "mahabharata_chunks.json"
        with open(out, "w", encoding="utf-8") as f:
            json.dump(maha_chunks, f, ensure_ascii=False, indent=2)
        print(f"[Mahabharata] {len(maha_clean)} paras → {len(maha_chunks)} chunks → {out}")
        total_chunks += len(maha_chunks)
    else:
        print("[Mahabharata] mahabharata_clean.json not found. Run clean.py first.")

    print()
    print(f"✅ Total chunks produced: {total_chunks}")
    print("Next: Run tag.py")
