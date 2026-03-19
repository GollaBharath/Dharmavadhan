#!/usr/bin/env python3
"""
Phase 1, Step 6: tag.py — Auto-tag chunks with themes from the taxonomy.

Uses keyword matching + rule-based classification as defined in 03_DATA_PIPELINE.md.
Also enriches life_application fields for Ramayana/Mahabharata chunks.
"""

import json
import re
from pathlib import Path

PROCESSED_DIR = Path(__file__).parent / "processed"


# ---------------------------------------------------------------------------
# Theme taxonomy (from 03_DATA_PIPELINE.md + 02_BUILD_PHASES.md)
# ---------------------------------------------------------------------------

THEME_KEYWORDS: dict[str, list[str]] = {
    "duty": ["duty", "dharma", "obligation", "responsibility", "role", "calling", "svadharma",
             "righteous", "rightfully", "must act", "one's duty"],
    "karma": ["karma", "action", "deeds", "consequence", "reap", "sow", "fruit of action",
              "fruits of work", "result of deeds", "karmic"],
    "detachment": ["detachment", "fruits", "attachment", "desire", "renunciation", "letting go",
                   "non-attachment", "unattached", "without desire", "selfless", "nishkama",
                   "neither attached", "not desirous"],
    "grief": ["grief", "sorrow", "loss", "mourning", "lament", "weep", "tears", "bereaved",
              "despair", "lamentation", "grieve", "mourn", "sad", "sadness", "anguish"],
    "death": ["death", "die", "mortal", "immortal", "soul", "atman", "rebirth", "reincarnation",
              "afterlife", "eternal", "indestructible", "undying", "perish", "departed", "deceased"],
    "anger": ["anger", "wrath", "fury", "rage", "temper", "wrathful", "furious", "enraged",
              "ire", "indignation", "hot-tempered", "inflamed"],
    "ego": ["ego", "pride", "arrogance", "vanity", "humble", "humility", "conceit",
            "self-important", "boastful", "arrogant", "egoistic", "vain"],
    "love": ["love", "devotion", "bhakti", "compassion", "kindness", "beloved",
              "affectionate", "tender", "loving", "merciful", "grace", "gracious"],
    "fear": ["fear", "courage", "brave", "strength", "cowardice", "afraid", "frightened",
             "terror", "dread", "fearless", "heroic", "valour", "valiant", "bold"],
    "purpose": ["purpose", "meaning", "path", "dharma", "mission", "calling", "direction",
                "goal of life", "aim", "objective", "fulfillment", "destiny"],
    "family": ["family", "father", "mother", "son", "daughter", "brother", "sister",
               "husband", "wife", "child", "children", "kin", "kinsmen", "relatives"],
    "forgiveness": ["forgive", "mercy", "pardon", "compassion", "reconcile", "forgiveness",
                    "clemency", "magnanimous", "let go of grudge"],
    "wealth": ["wealth", "money", "gold", "riches", "poverty", "greed", "greedy",
               "covetous", "possessions", "material", "worldly goods", "treasure"],
    "peace": ["peace", "calm", "stillness", "moksha", "liberation", "equanimity",
              "tranquil", "serene", "serenity", "undisturbed", "unperturbed", "inner peace"],
    "truth": ["truth", "knowledge", "wisdom", "discernment", "ignorance", "maya",
              "illusion", "reality", "self-knowledge", "true nature", "enlightenment"],
    "faith": ["faith", "trust", "surrender", "God", "divine", "Lord", "Krishna", "Rama",
              "Vishnu", "Shiva", "Brahman", "devotee", "worship", "prayer", "shraddha"],
    "impermanence": ["impermanent", "transient", "fleeting", "temporary", "ephemeral",
                     "passing", "change", "unchanging", "eternal", "perishable"],
    "self_control": ["self-control", "discipline", "restrain", "mastery", "control the mind",
                     "conquer the senses", "subduing", "temperate", "moderation"],
    "action": ["action", "work", "perform", "do your duty", "act", "effort", "endeavor",
               "strive", "exert", "labor"],
}

# Tag that overrides or adds when specific character/location names appear
ENTITY_TAGS: dict[str, list[str]] = {
    "duty": ["Arjuna", "warrior", "kshatriya", "battlefield"],
    "grief": ["Arjuna wept", "Rama wept", "lamented", "wailed"],
    "faith": ["Krishna said", "Lord said", "Rama said", "the Lord"],
    "family": ["Dhritarashtra", "Pandavas", "Kauravas", "Dasaratha", "Sita", "Lakshmana"],
}


def auto_tag(text: str, existing_tags: list[str] | None = None) -> list[str]:
    """
    Assign theme tags based on keyword matching.
    Returns a deduplicated list of tags.
    """
    lower = text.lower()
    tags: set[str] = set(existing_tags or [])

    for theme, keywords in THEME_KEYWORDS.items():
        for kw in keywords:
            if kw.lower() in lower:
                tags.add(theme)
                break  # one keyword is enough per theme

    # Entity-based boosting
    for theme, entities in ENTITY_TAGS.items():
        for ent in entities:
            if ent.lower() in lower:
                tags.add(theme)
                break

    return sorted(tags)


# ---------------------------------------------------------------------------
# Life application templates for Ramayana/Mahabharata
# ---------------------------------------------------------------------------

LIFE_APPLICATION_MAP: dict[str, str] = {
    "duty": "When struggling with responsibilities, obligations, or questioning your role.",
    "karma": "When worried about consequences, past actions, or the fruits of your work.",
    "detachment": "When overly attached to outcomes, possessions, or relationships.",
    "grief": "When experiencing loss, bereavement, or deep sorrow.",
    "death": "When confronting mortality, fear of death, or questions about the soul.",
    "anger": "When overwhelmed by anger, resentment, or inability to forgive.",
    "ego": "When pride or ego is causing conflict or disconnection.",
    "love": "When the heart longs for connection, compassion, or devotion.",
    "fear": "When fear, anxiety, or cowardice is holding you back.",
    "purpose": "When feeling lost, directionless, or questioning the meaning of life.",
    "family": "When navigating family conflicts, duties to loved ones, or relationships.",
    "forgiveness": "When struggling to forgive yourself or others.",
    "wealth": "When tempted by greed, wealth, or material desires.",
    "peace": "When seeking inner stillness, liberation, or peace of mind.",
    "truth": "When seeking clarity, wisdom, or understanding of reality.",
    "faith": "When doubt arises or you need to reconnect with the divine.",
    "impermanence": "When struggling with change, loss, or the temporary nature of life.",
    "self_control": "When battling the mind, senses, or destructive habits.",
    "action": "When paralyzed by inaction, doubt, or fear of making a move.",
}


def build_life_application(tags: list[str], existing: str = "") -> str:
    """Generate a life_application field based on primary tags."""
    if existing and len(existing) > 20:
        return existing
    if not tags:
        return "When seeking guidance from the wisdom of Indian sacred texts."
    # Use the first 2 most common tags
    apps = [LIFE_APPLICATION_MAP[t] for t in tags[:2] if t in LIFE_APPLICATION_MAP]
    if apps:
        return " ".join(apps)
    return "When seeking guidance from the wisdom of Indian sacred texts."


# ---------------------------------------------------------------------------
# Process all chunk files
# ---------------------------------------------------------------------------

def tag_chunk_file(in_path: Path, out_path: Path) -> int:
    with open(in_path, encoding="utf-8") as f:
        chunks: list[dict] = json.load(f)

    tagged = 0
    for chunk in chunks:
        embed_text = chunk.get("text_for_embedding") or chunk.get("english", "")
        context_text = chunk.get("context", "")
        full_text = f"{embed_text} {context_text}"

        chunk["themes"] = auto_tag(full_text, chunk.get("themes"))
        tagged += 1

        # Enrich life_application for non-Gita chunks if missing
        if not chunk.get("life_application"):
            chunk["life_application"] = build_life_application(chunk["themes"])

    with open(out_path, "w", encoding="utf-8") as f:
        json.dump(chunks, f, ensure_ascii=False, indent=2)

    return tagged


if __name__ == "__main__":
    print("=" * 60)
    print("Dharma AI — Phase 1: Tagging chunks with themes")
    print("=" * 60)

    files = [
        ("gita_chunks.json", "gita_chunks.json"),
        ("ramayana_chunks.json", "ramayana_chunks.json"),
        ("mahabharata_chunks.json", "mahabharata_chunks.json"),
    ]

    total = 0
    for in_name, out_name in files:
        in_path = PROCESSED_DIR / in_name
        if not in_path.exists():
            print(f"[Tag] {in_name} not found — skipping. Run chunk.py first.")
            continue
        out_path = PROCESSED_DIR / out_name  # overwrite with tagged version
        count = tag_chunk_file(in_path, out_path)
        total += count
        print(f"[Tag] {in_name}: {count} chunks tagged ✓")

        # Print tag distribution sample
        with open(out_path, encoding="utf-8") as f:
            chunks = json.load(f)
        from collections import Counter
        tag_counts = Counter(t for c in chunks for t in c.get("themes", []))
        top = tag_counts.most_common(10)
        print(f"      Top themes: {', '.join(f'{t}({n})' for t, n in top)}")
        print()

    print(f"✅ Total chunks tagged: {total}")
    print("Next: Run embed_and_load.py")
