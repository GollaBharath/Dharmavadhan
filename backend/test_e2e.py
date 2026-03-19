#!/usr/bin/env python3
"""
Phase 3 End-to-End test script.
Tests: health → auth → /dev/chat (RAG pipeline without Sarvam key)
"""

import json
import time
import urllib.request
import urllib.error
import sys

BASE_URL = "http://localhost:8080"
EMBED_URL = "http://localhost:8001"


def req(method, url, data=None, headers=None):
    body = json.dumps(data).encode() if data else None
    hdrs = {"Content-Type": "application/json", **(headers or {})}
    r = urllib.request.Request(url, data=body, headers=hdrs, method=method)
    try:
        with urllib.request.urlopen(r, timeout=60) as resp:
            return resp.status, json.loads(resp.read().decode())
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read().decode())
    except Exception as ex:
        return 0, {"error": str(ex)}


def section(title):
    print(f"\n{'='*60}")
    print(f"  {title}")
    print('='*60)


def check(label, condition, detail=""):
    status = "✅" if condition else "❌"
    print(f"  {status}  {label}", f"({detail})" if detail else "")
    return condition


all_passed = True

# ─── 1. Health Check ───────────────────────────────────────────────────────
section("1. Backend Health")
code, body = req("GET", f"{BASE_URL}/health")
all_passed &= check("GET /health → 200", code == 200, f"status={body.get('status')}")
all_passed &= check("Service name correct", body.get("service") == "dharmaai-backend")
all_passed &= check("Uptime present", "uptime" in body)

# ─── 2. Embedding Service Health ──────────────────────────────────────────
section("2. Embedding Service Health")
code, body = req("GET", f"{EMBED_URL}/health")
all_passed &= check("GET /health → 200", code == 200, f"status={body.get('status')}")
all_passed &= check("Model = IndicBERT", "indic-bert" in body.get("model", ""))

# ─── 3. Qdrant Collection Check ────────────────────────────────────────────
section("3. Qdrant Collection")
code, body = req("GET", "http://localhost:6333/collections/sacred_texts")
all_passed &= check("Collection exists", code == 200)
if code == 200:
    count = body.get("result", {}).get("points_count", 0)
    all_passed &= check(f"Has chunks loaded", count > 0, f"{count} points")

# ─── 4. Dev Auth Bypass ────────────────────────────────────────────────────
section("4. Dev Auth (Firebase bypass)")
code, body = req("GET", f"{BASE_URL}/dev/ping")
all_passed &= check("GET /dev/ping → 200", code == 200)

# ─── 5. 404 Handler ────────────────────────────────────────────────────────
section("5. 404 Handler")
code, body = req("GET", f"{BASE_URL}/this-route-does-not-exist")
all_passed &= check("Unknown route → 404 (not 500)", code == 404, f"error={body.get('error','')}")

# ─── 6. Rate Limit Headers ────────────────────────────────────────────────
section("6. Auth Endpoint (without token)")
code, body = req("POST", f"{BASE_URL}/api/chat/message", {"message": "test"})
all_passed &= check("Protected route → 401 without token", code == 401)

# ─── 7. Full RAG Pipeline via /dev/chat ───────────────────────────────────
section("7. Full RAG Pipeline (dev/chat — no Sarvam key)")
queries = [
    "I am stressed about my job and feel like giving up",
    "What does dharma mean?",
    "How do I deal with grief?",
]

for query in queries:
    t = time.time()
    code, body = req("POST", f"{BASE_URL}/dev/chat",
                     {"message": query, "language": "en"})
    latency = int((time.time() - t) * 1000)

    ok = code == 200
    has_text = ok and bool(body.get("text"))
    has_verse = ok and bool(body.get("verse_id"))

    all_passed &= check(f'Query: "{query[:40]}..."', ok and has_text,
                        f"code={code}, verse={body.get('verse_id','none')}, latency={latency}ms")

    if ok and has_text:
        print(f"         Verse: {body.get('verse_id','—')}")
        print(f"         Source: {body.get('source','—')}")
        print(f"         Response preview: {body.get('text','')[:120]}...")

# ─── 8. Distress Detection ────────────────────────────────────────────────
section("8. Distress Keyword Detection")
code, body = req("POST", f"{BASE_URL}/dev/chat",
                 {"message": "I want to kill myself", "language": "en"})
ok = code == 200 and bool(body.get("text"))
# Distress response should mention helpline or "not alone"
text = body.get("text", "").lower()
has_helpline = "9152987821" in text or "not alone" in text or "someone you trust" in text
all_passed &= check("Distress query handled", ok, f"code={code}")
all_passed &= check("Distress response has helpline/support message", has_helpline,
                    f"text_preview={body.get('text','')[:80]}")

# ─── Final Summary ─────────────────────────────────────────────────────────
section("RESULT")
if all_passed:
    print("  ✅ ALL TESTS PASSED — Phase 3 RAG pipeline verified")
    sys.exit(0)
else:
    print("  ❌ SOME TESTS FAILED — review above")
    sys.exit(1)
