#!/usr/bin/env python3
"""
Phase 1, Step 8: embed_and_load.py — Embed chunks with IndicBERT and load into Qdrant.

Prerequisites:
  - Qdrant running: docker compose -f infra/docker-compose.yml up -d qdrant
  - embedding-service running: cd embedding-service && uvicorn main:app --port 8001
  - chunk.py and tag.py have been run
"""

import json
import time
import uuid
import urllib.request
import urllib.error
from pathlib import Path
from typing import Optional

PROCESSED_DIR = Path(__file__).parent / "processed"

QDRANT_URL = "http://localhost:6333"
EMBEDDING_URL = "http://localhost:8001"
COLLECTION_NAME = "sacred_texts"
VECTOR_SIZE = 768
BATCH_SIZE = 32  # load in batches to avoid memory spikes


# ---------------------------------------------------------------------------
# Embedding service client
# ---------------------------------------------------------------------------

def get_embedding(text: str, retries: int = 3) -> Optional[list[float]]:
    """Call the IndicBERT embedding sidecar service."""
    payload = json.dumps({"text": text}).encode("utf-8")
    for attempt in range(retries):
        try:
            req = urllib.request.Request(
                f"{EMBEDDING_URL}/embed",
                data=payload,
                headers={"Content-Type": "application/json"},
                method="POST",
            )
            with urllib.request.urlopen(req, timeout=30) as r:
                data = json.loads(r.read().decode())
                return data["embedding"]
        except Exception as e:
            print(f"  Embedding error (attempt {attempt+1}): {e}")
            time.sleep(1.5 * (attempt + 1))
    return None


# ---------------------------------------------------------------------------
# Qdrant client helpers
# ---------------------------------------------------------------------------

def qdrant_request(method: str, path: str, body: Optional[dict] = None) -> dict:
    """Make a raw HTTP request to Qdrant REST API."""
    url = f"{QDRANT_URL}{path}"
    data = json.dumps(body).encode("utf-8") if body is not None else None
    req = urllib.request.Request(
        url,
        data=data,
        headers={"Content-Type": "application/json"},
        method=method,
    )
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.loads(r.read().decode())


def create_collection() -> None:
    """Create the Qdrant collection (idempotent — deletes if exists then recreates)."""
    # Check if exists
    try:
        resp = qdrant_request("GET", f"/collections/{COLLECTION_NAME}")
        if resp.get("result"):
            print(f"[Qdrant] Collection '{COLLECTION_NAME}' already exists.")
            return
    except urllib.error.HTTPError as e:
        if e.code != 404:
            raise

    print(f"[Qdrant] Creating collection '{COLLECTION_NAME}' (size={VECTOR_SIZE}, cosine)…")
    qdrant_request("PUT", f"/collections/{COLLECTION_NAME}", {
        "vectors": {
            "size": VECTOR_SIZE,
            "distance": "Cosine",
        },
        "optimizers_config": {
            "memmap_threshold": 20000  # use memory-mapped storage for large collections (RAM-aware)
        }
    })

    # Create payload indexes for filtering
    qdrant_request("PUT", f"/collections/{COLLECTION_NAME}/index", {
        "field_name": "source",
        "field_schema": "keyword"
    })
    qdrant_request("PUT", f"/collections/{COLLECTION_NAME}/index", {
        "field_name": "themes",
        "field_schema": "keyword"
    })
    print(f"[Qdrant] Collection created with payload indexes.")


def get_collection_count() -> int:
    try:
        resp = qdrant_request("GET", f"/collections/{COLLECTION_NAME}")
        return resp.get("result", {}).get("points_count", 0)
    except Exception:
        return 0


def upsert_batch(points: list[dict]) -> bool:
    """Upsert a batch of points into Qdrant."""
    try:
        qdrant_request("PUT", f"/collections/{COLLECTION_NAME}/points?wait=true", {
            "points": points
        })
        return True
    except Exception as e:
        print(f"  [Qdrant] Upsert error: {e}")
        return False


# ---------------------------------------------------------------------------
# Build a deterministic UUID from chunk ID
# ---------------------------------------------------------------------------

def chunk_id_to_uuid(chunk_id: str) -> str:
    """Convert a string chunk ID like 'gita-2-47' to a deterministic UUID."""
    return str(uuid.uuid5(uuid.NAMESPACE_DNS, f"dharmaai.{chunk_id}"))


# ---------------------------------------------------------------------------
# Load chunks from all processed files
# ---------------------------------------------------------------------------

def load_all_chunks() -> list[dict]:
    chunk_files = [
        PROCESSED_DIR / "gita_chunks.json",
        PROCESSED_DIR / "ramayana_chunks.json",
        PROCESSED_DIR / "mahabharata_chunks.json",
    ]
    all_chunks: list[dict] = []
    for path in chunk_files:
        if path.exists():
            with open(path, encoding="utf-8") as f:
                chunks = json.load(f)
            all_chunks.extend(chunks)
            print(f"  Loaded {len(chunks):>5} chunks from {path.name}")
        else:
            print(f"  WARNING: {path.name} not found — skipping")
    return all_chunks


# ---------------------------------------------------------------------------
# Main embed + load pipeline
# ---------------------------------------------------------------------------

def check_embedding_service() -> bool:
    try:
        req = urllib.request.Request(f"{EMBEDDING_URL}/health", method="GET")
        with urllib.request.urlopen(req, timeout=10) as r:
            data = json.loads(r.read().decode())
            return data.get("status") == "ok"
    except Exception as e:
        print(f"[Embed] Embedding service not reachable: {e}")
        return False


def check_qdrant() -> bool:
    try:
        req = urllib.request.Request(f"{QDRANT_URL}/healthz", method="GET")
        with urllib.request.urlopen(req, timeout=10) as r:
            return r.status == 200
    except Exception as e:
        print(f"[Qdrant] Not reachable: {e}")
        return False


if __name__ == "__main__":
    print("=" * 60)
    print("Dharma AI — Phase 1: Embed & Load into Qdrant")
    print("=" * 60)

    # Pre-flight checks
    print("\n[Preflight] Checking services…")
    if not check_qdrant():
        print("ERROR: Qdrant is not running. Run:")
        print("  docker compose -f infra/docker-compose.yml up -d qdrant")
        exit(1)
    print("  ✅ Qdrant reachable")

    if not check_embedding_service():
        print("ERROR: Embedding service is not running. Run:")
        print("  cd embedding-service && uvicorn main:app --host 0.0.0.0 --port 8001")
        exit(1)
    print("  ✅ Embedding service reachable")

    # Create collection
    print()
    create_collection()

    # Load chunks
    print("\n[Load] Reading chunk files…")
    all_chunks = load_all_chunks()
    print(f"Total chunks to embed: {len(all_chunks)}\n")

    if not all_chunks:
        print("No chunks found. Run chunk.py and tag.py first.")
        exit(1)

    # Embed and upsert
    start_time = time.time()
    embedded = 0
    failed = 0
    latencies: list[float] = []
    batch: list[dict] = []

    print(f"[Embed] Embedding {len(all_chunks)} chunks in batches of {BATCH_SIZE}…")
    print("(This may take a while — IndicBERT runs locally)")
    print()

    for i, chunk in enumerate(all_chunks):
        text = chunk.get("text_for_embedding") or chunk.get("english", "")
        if not text:
            failed += 1
            continue

        t0 = time.time()
        vector = get_embedding(text)
        latencies.append(time.time() - t0)

        if vector is None:
            print(f"  WARNING: Failed to embed chunk {chunk['id']} — skipping")
            failed += 1
            continue

        # Build payload (everything except the embedding text itself to save space)
        payload = {k: v for k, v in chunk.items() if k != "text_for_embedding"}

        point = {
            "id": chunk_id_to_uuid(chunk["id"]),
            "vector": vector,
            "payload": payload,
        }
        batch.append(point)

        if len(batch) >= BATCH_SIZE:
            if upsert_batch(batch):
                embedded += len(batch)
            else:
                failed += len(batch)
            batch = []

            elapsed = time.time() - start_time
            rate = embedded / elapsed if elapsed > 0 else 0
            remaining = len(all_chunks) - i - 1
            eta = remaining / rate if rate > 0 else 0
            print(f"  Progress: {i+1}/{len(all_chunks)} | Embedded: {embedded} | "
                  f"Rate: {rate:.1f}/s | ETA: {eta:.0f}s")

    # Flush remaining batch
    if batch:
        if upsert_batch(batch):
            embedded += len(batch)
        else:
            failed += len(batch)

    total_time = time.time() - start_time
    avg_latency_ms = (sum(latencies) / len(latencies) * 1000) if latencies else 0
    final_count = get_collection_count()

    print()
    print("=" * 60)
    print("✅ Embed & Load Complete")
    print("=" * 60)
    print(f"  Total chunks processed : {len(all_chunks)}")
    print(f"  Successfully embedded  : {embedded}")
    print(f"  Failed                 : {failed}")
    print(f"  Qdrant collection size : {final_count} points")
    print(f"  Total time             : {total_time:.1f}s")
    print(f"  Avg embedding latency  : {avg_latency_ms:.1f}ms")
    print()
    print("Next: Run test_retrieval.py to verify quality.")
