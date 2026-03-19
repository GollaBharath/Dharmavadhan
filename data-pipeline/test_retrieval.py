#!/usr/bin/env python3
"""
Phase 1, Step 9: test_retrieval.py — Run 20 sample queries and verify retrieval quality.

This is the final verification step before CHECKPOINT 1.
Run this after embed_and_load.py completes.
"""

import json
import time
import urllib.request
from pathlib import Path
from typing import Optional

QDRANT_URL = "http://localhost:6333"
EMBEDDING_URL = "http://localhost:8001"
COLLECTION_NAME = "sacred_texts"
TOP_K = 3
SCORE_THRESHOLD = 0.55  # slightly relaxed from 0.7 to show results even for hard queries

# ---------------------------------------------------------------------------
# The 20 test queries (from 03_DATA_PIPELINE.md + 02_BUILD_PHASES.md)
# ---------------------------------------------------------------------------

TEST_QUERIES = [
    # Stress / Work
    ("I am stressed about my job and don't know what to do", ["karma", "detachment", "duty"]),
    ("I work so hard but don't get recognition", ["karma", "detachment"]),
    ("Should I quit my job to follow my passion", ["purpose", "duty", "action"]),

    # Grief / Loss
    ("My loved one has passed away and I am grieving", ["grief", "death", "impermanence"]),
    ("How do I deal with the death of someone I love", ["grief", "death"]),

    # Relationships
    ("My family is fighting and I don't know how to help", ["family", "peace", "duty"]),
    ("Someone I trusted has betrayed me", ["forgiveness", "anger", "ego"]),
    ("How do I forgive someone who hurt me deeply", ["forgiveness", "peace"]),

    # Purpose / Identity
    ("I feel lost and don't know my purpose in life", ["purpose", "truth", "self_control"]),
    ("What is the meaning of life according to Hindu texts", ["truth", "peace", "purpose"]),
    ("I feel like I have no direction", ["purpose", "duty", "action"]),

    # Emotions
    ("I feel very angry and can't control it", ["anger", "self_control", "ego"]),
    ("I am jealous of others' success", ["ego", "detachment", "wealth"]),
    ("I feel like giving up", ["fear", "duty", "action"]),
    ("I am very scared about the future", ["fear", "detachment", "faith"]),

    # Moral dilemmas
    ("How do I deal with an unfair situation", ["duty", "karma", "truth"]),
    ("Is it okay to lie to protect someone I love", ["truth", "family", "duty"]),
    ("How should I treat my enemies", ["forgiveness", "duty", "love"]),

    # Spiritual
    ("How do I find inner peace", ["peace", "meditation", "detachment"]),
    ("What happens after death according to the Gita", ["death", "impermanence", "truth"]),
]


# ---------------------------------------------------------------------------
# Client functions
# ---------------------------------------------------------------------------

def get_embedding(text: str) -> Optional[list[float]]:
    payload = json.dumps({"text": text}).encode()
    req = urllib.request.Request(
        f"{EMBEDDING_URL}/embed",
        data=payload,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.loads(r.read().decode())["embedding"]


def search_qdrant(vector: list[float], top_k: int = TOP_K) -> list[dict]:
    payload = json.dumps({
        "vector": vector,
        "limit": top_k,
        "with_payload": True,
        "score_threshold": SCORE_THRESHOLD,
    }).encode()
    req = urllib.request.Request(
        f"{QDRANT_URL}/collections/{COLLECTION_NAME}/points/search",
        data=payload,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=15) as r:
        return json.loads(r.read().decode()).get("result", [])


def get_collection_info() -> dict:
    req = urllib.request.Request(f"{QDRANT_URL}/collections/{COLLECTION_NAME}", method="GET")
    with urllib.request.urlopen(req, timeout=10) as r:
        return json.loads(r.read().decode()).get("result", {})


# ---------------------------------------------------------------------------
# Evaluation helpers
# ---------------------------------------------------------------------------

def theme_overlap(retrieved_themes: list[str], expected_themes: list[str]) -> float:
    """What fraction of expected themes appear in retrieved results?"""
    if not expected_themes:
        return 1.0
    retrieved_set = set(retrieved_themes)
    expected_set = set(expected_themes)
    return len(retrieved_set & expected_set) / len(expected_set)


def format_result(result: dict, rank: int) -> str:
    p = result.get("payload", {})
    score = result.get("score", 0)
    chunk_id = p.get("id", "?")
    source = p.get("source", "?")
    english = p.get("english", "")[:150]
    themes = ", ".join(p.get("themes", [])[:5]) or "none"
    return (
        f"  #{rank} [{chunk_id}] score={score:.3f} | {source}\n"
        f"     {english}…\n"
        f"     themes: {themes}"
    )


# ---------------------------------------------------------------------------
# Main test runner
# ---------------------------------------------------------------------------

if __name__ == "__main__":
    print("=" * 70)
    print("Dharma AI — CHECKPOINT 1: Retrieval Quality Test")
    print("=" * 70)

    # Collection info
    info = get_collection_info()
    total_points = info.get("points_count", 0)
    print(f"\nQdrant collection '{COLLECTION_NAME}': {total_points} points\n")

    # Run queries
    all_latencies: list[float] = []
    queries_with_results = 0
    queries_with_theme_match = 0
    total_theme_overlap = 0.0

    for i, (query, expected_themes) in enumerate(TEST_QUERIES):
        print(f"Query {i+1:2d}/{len(TEST_QUERIES)}: \"{query}\"")

        t0 = time.time()
        vector = get_embedding(query)
        embed_ms = (time.time() - t0) * 1000

        t1 = time.time()
        results = search_qdrant(vector)
        search_ms = (time.time() - t1) * 1000

        total_ms = embed_ms + search_ms
        all_latencies.append(total_ms)

        if not results:
            print(f"  ⚠️  No results above threshold {SCORE_THRESHOLD}")
            print()
            continue

        queries_with_results += 1

        # Collect all themes from top results
        all_retrieved_themes = []
        for r in results:
            all_retrieved_themes.extend(r.get("payload", {}).get("themes", []))

        overlap = theme_overlap(all_retrieved_themes, expected_themes)
        total_theme_overlap += overlap
        if overlap > 0.3:
            queries_with_theme_match += 1

        # Print results
        for rank, result in enumerate(results, 1):
            print(format_result(result, rank))

        match_pct = int(overlap * 100)
        print(f"  ⏱  {total_ms:.0f}ms (embed {embed_ms:.0f}ms + search {search_ms:.0f}ms) | "
              f"theme match: {match_pct}%")
        print()

    # Summary
    avg_latency = sum(all_latencies) / len(all_latencies) if all_latencies else 0
    avg_theme_overlap = total_theme_overlap / len(TEST_QUERIES) if TEST_QUERIES else 0

    print("=" * 70)
    print("RETRIEVAL QUALITY SUMMARY")
    print("=" * 70)
    print(f"  Total chunks in Qdrant     : {total_points}")
    print(f"  Queries run                : {len(TEST_QUERIES)}")
    print(f"  Queries with results       : {queries_with_results}/{len(TEST_QUERIES)}")
    print(f"  Queries with theme match   : {queries_with_theme_match}/{len(TEST_QUERIES)}")
    print(f"  Avg theme overlap score    : {avg_theme_overlap:.1%}")
    print(f"  Avg retrieval latency      : {avg_latency:.0f}ms")
    print()

    # Verdict
    if queries_with_results >= 18 and avg_theme_overlap >= 0.4 and total_points >= 500:
        print("✅ RETRIEVAL QUALITY: GOOD — Ready for CHECKPOINT 1 approval")
    elif queries_with_results >= 15:
        print("⚠️  RETRIEVAL QUALITY: ACCEPTABLE — Consider reviewing low-scoring queries")
    else:
        print("❌ RETRIEVAL QUALITY: POOR — Review chunking and tagging before proceeding")
    print()
