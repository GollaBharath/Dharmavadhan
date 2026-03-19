# Build Phases — Dharma AI

## How to Use This File
Work through phases IN ORDER. Do not skip ahead.
At each CHECKPOINT, stop completely and wait for human to test and approve before continuing.

---

## PHASE 1 — Data Foundation
**Goal:** Sacred texts embedded and queryable in Qdrant
**Files to produce:** `data-pipeline/` directory

### Steps
1. Download Bhagavad Gita dataset (Kaggle CSV — 700 verses with Sanskrit, transliteration, English)
2. Download Valmiki Ramayana (sacred-texts.com scrape or existing GitHub dataset)
3. Download Mahabharata — Ganguli translation, prioritize these books:
   - Bhishma Parva (contains the Gita context)
   - Shanti Parva (dharma/wisdom teachings)
   - Vana Parva (stories with life lessons)
4. Write `data-pipeline/clean.py` — normalize, deduplicate, fix encoding
5. Write `data-pipeline/chunk.py` — chunk into structured records (see schema below)
6. Write `data-pipeline/tag.py` — auto-tag chunks with themes (see tag taxonomy below)
7. Set up Qdrant locally via Docker
8. Write `data-pipeline/embed_and_load.py` — IndicBERT embeddings → Qdrant
9. Write `data-pipeline/test_retrieval.py` — test 20 sample queries, print top 3 results each

### Chunk Schema (CRITICAL — this drives RAG quality)
```json
{
  "id": "gita-2-47",
  "source": "Bhagavad Gita",
  "book": "Bhagavad Gita",
  "chapter": 2,
  "verse": 47,
  "sanskrit": "कर्मण्येवाधिकारस्ते मा फलेषु कदाचन",
  "transliteration": "karmanye vadhikaraste ma phaleshu kadachana",
  "english": "You have the right to perform your duties but not to the fruits of your actions.",
  "themes": ["duty", "detachment", "action", "karma", "work"],
  "context": "Krishna advising Arjuna on the battlefield about performing one's duty without attachment to outcomes.",
  "life_application": "When facing anxiety about results at work, relationships, or any endeavor."
}
```

### Theme Tag Taxonomy
Use these tags consistently:
- duty, dharma, karma, action, detachment
- grief, loss, death, impermanence
- anger, ego, pride, jealousy
- love, devotion, bhakti, surrender
- fear, courage, strength, resilience
- purpose, meaning, identity, self
- family, relationships, forgiveness
- wealth, desire, temptation, maya
- peace, moksha, liberation, meditation
- truth, knowledge, wisdom, discernment

### Docker Compose for Qdrant
```yaml
version: '3.8'
services:
  qdrant:
    image: qdrant/qdrant:latest
    ports:
      - "6333:6333"
    volumes:
      - ./qdrant_data:/qdrant/storage
```

---

## ⛔ CHECKPOINT 1 — Data Verification
**STOP HERE. Do not proceed to Phase 2.**

### What to tell the human:
```
CHECKPOINT 1 REACHED — Data Pipeline Complete

Please test the retrieval by running:
  python data-pipeline/test_retrieval.py

This will run 20 sample queries and show the top 3 retrieved verses for each.

Sample queries included:
- "I am stressed about my job and don't know what to do"
- "My loved one has passed away and I am grieving"
- "I feel like giving up on my goals"
- "How do I deal with an angry person"
- "What is the purpose of life"
- "I am struggling with temptation"
- "How should I treat my enemies"
- "I feel lost and don't know my purpose"

Review the results. Are the retrieved verses relevant?
Reply 'CHECKPOINT 1 APPROVED' to continue to Phase 2.
Or describe what's wrong and I will fix the chunking/tagging.

Stats:
- Total chunks loaded: [print count]
- Qdrant collection size: [print size]
- Sample retrieval latency: [print avg ms]
```

---

## PHASE 2 — Backend Skeleton
**Goal:** Go backend running with DB, Redis, auth middleware
**Directory:** `backend/`

### Steps
1. `go mod init dharmaai/backend`
2. Install deps: Fiber, pgx, redis client, gorilla websocket, asynq, prometheus
3. Write `backend/cmd/main.go` — app entrypoint
4. Write `backend/internal/db/postgres.go` — connection pool, migrations
5. Write PostgreSQL schema migrations (see schema below)
6. Write `backend/internal/cache/redis.go` — connection, get/set helpers
7. Write `backend/internal/auth/firebase.go` — verify Firebase JWT tokens
8. Write `backend/internal/handlers/health.go` — GET /health endpoint
9. Write `backend/internal/handlers/auth.go` — POST /auth/verify
10. Write Traefik config for local dev
11. Write `docker-compose.yml` for local dev (postgres, redis, qdrant, traefik)

### PostgreSQL Schema
```sql
-- Users
CREATE TABLE users (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  firebase_uid VARCHAR(128) UNIQUE NOT NULL,
  phone VARCHAR(20),
  preferred_language VARCHAR(10) DEFAULT 'en',
  created_at TIMESTAMPTZ DEFAULT NOW()
);

-- Sessions (chat conversations)
CREATE TABLE sessions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID REFERENCES users(id),
  created_at TIMESTAMPTZ DEFAULT NOW(),
  last_active TIMESTAMPTZ DEFAULT NOW()
);

-- Messages
CREATE TABLE messages (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  session_id UUID REFERENCES sessions(id),
  role VARCHAR(10) NOT NULL, -- 'user' or 'assistant'
  content TEXT NOT NULL,
  verse_id VARCHAR(50), -- e.g. "gita-2-47"
  audio_url TEXT, -- R2 URL for TTS audio
  created_at TIMESTAMPTZ DEFAULT NOW()
);

-- Saved Verses
CREATE TABLE saved_verses (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID REFERENCES users(id),
  verse_id VARCHAR(50) NOT NULL,
  notes TEXT,
  created_at TIMESTAMPTZ DEFAULT NOW(),
  UNIQUE(user_id, verse_id)
);
```

---

## PHASE 3 — AI Pipeline
**Goal:** Full query → verse retrieval → LLM response → TTS audio working
**Directory:** `backend/internal/ai/` and `embedding-service/`

### Steps
1. Write `embedding-service/main.py` — FastAPI server wrapping IndicBERT
   - POST /embed — takes text, returns vector
   - GET /health
2. Write `backend/internal/ai/embedder.go` — Go client for embedding service
3. Write `backend/internal/ai/qdrant.go` — vector search client
4. Write `backend/internal/ai/sarvam.go` — Sarvam API client:
   - Translate (input → English, output → user language)
   - LLM completion (Sarvam-2B)
   - Bulbul TTS
   - Vakyansh STT
5. Write `backend/internal/ai/rag.go` — full RAG pipeline:
   - translate input → embed → search Qdrant → build prompt → LLM → translate output
6. Write `backend/internal/ai/prompt.go` — system prompt + prompt templates
7. Write `backend/internal/cache/query_cache.go` — cache RAG results in Redis (TTL 24h)
8. Write `backend/internal/storage/r2.go` — upload/retrieve audio from Cloudflare R2
9. Write `backend/internal/handlers/chat.go` — POST /chat/message (non-streaming test endpoint)
10. Write end-to-end test script

### System Prompt (CRITICAL — use this exactly)
```
You are Dharma, a wise and compassionate spiritual guide deeply versed in the sacred texts of India — 
the Bhagavad Gita, Ramayana, and Mahabharata.

Your role is to offer guidance rooted ONLY in the wisdom of these texts. 
You have been given a relevant verse from the sacred texts. Use it as the foundation of your response.

RESPONSE FORMAT (always follow this structure):
1. The Verse — present the verse (in Sanskrit if available, then English translation)
2. What the Text Teaches — explain the verse's meaning in simple, warm language (2-3 sentences)
3. Guidance for You — connect the teaching directly to the person's situation (3-4 sentences)

TONE: Calm, warm, reverent. Like a wise elder who genuinely cares.
LANGUAGE: Simple and accessible. Not academic. Not preachy.

STRICT RULES:
- Never give medical, legal, or financial advice
- Never make political statements
- If someone expresses suicidal thoughts or severe distress, gently acknowledge their pain, 
  share a verse about courage and light, and encourage them to speak to someone they trust or 
  a counselor. Include: "You are not alone. Please talk to someone you trust."
- Never invent verses or misquote scripture
- Never claim to be a human or a real guru
- If you cannot find relevant guidance, say so honestly and offer a general verse of comfort
```

### RAG Pipeline Flow
```
User Input (any language)
  ↓
Sarvam Translate API → English
  ↓
IndicBERT Embedding Service → 768-dim vector
  ↓
Qdrant Search (top 3 results, score threshold 0.7)
  ↓
Build prompt: system_prompt + retrieved verses + conversation history (last 5 msgs) + user question
  ↓
Sarvam LLM API → response in English
  ↓
Sarvam Translate API → user's preferred language
  ↓
Sarvam Bulbul TTS → audio file
  ↓
Upload audio to Cloudflare R2
  ↓
Return: { text: "...", audio_url: "...", verse_id: "gita-2-47" }
```

---

## ⛔ CHECKPOINT 2 — Backend + AI Pipeline Verification
**STOP HERE. Do not proceed to Phase 4.**

### What to tell the human:
```
CHECKPOINT 2 REACHED — Backend + AI Pipeline Complete

The backend is running. Please test it:

1. Health check:
   curl http://localhost:8080/health

2. Test the full AI pipeline (no auth required for this test endpoint):
   curl -X POST http://localhost:8080/dev/chat \
     -H "Content-Type: application/json" \
     -d '{"message": "I am stressed about my job and feel like giving up", "language": "en"}'

3. Test in Hindi:
   curl -X POST http://localhost:8080/dev/chat \
     -H "Content-Type: application/json" \
     -d '{"message": "मुझे अपने काम में बहुत तनाव है", "language": "hi"}'

Expected response shape:
{
  "text": "...[verse + explanation + guidance]...",
  "audio_url": "https://...",
  "verse": { "id": "gita-2-47", "source": "Bhagavad Gita", ... }
}

Check:
- Is the retrieved verse relevant to the question?
- Is the guidance warm and appropriate?
- Does the Hindi translation sound natural?
- Is the audio URL accessible?

Reply 'CHECKPOINT 2 APPROVED' to continue to Phase 4 (WebSockets + Async).
Or describe issues and I will fix them.
```

---

## PHASE 4 — Realtime Layer
**Goal:** WebSocket streaming, async voice generation via Asynq
**Builds on:** Phase 3

### Steps
1. Write `backend/internal/ws/hub.go` — WebSocket connection manager
2. Write `backend/internal/ws/client.go` — per-connection client handler
3. Write `backend/internal/ws/handler.go` — WebSocket upgrade endpoint
4. Write `backend/internal/jobs/voice_job.go` — Asynq job for async TTS generation
5. Write `backend/internal/jobs/worker.go` — Asynq worker process
6. Modify chat flow: text response streams immediately via WebSocket, audio job queued separately
7. When audio is ready, push `{ type: "audio_ready", url: "..." }` via WebSocket

### WebSocket Message Protocol
```json
// Client → Server
{ "type": "message", "content": "My question here", "language": "te" }

// Server → Client (streaming text, word by word or sentence by sentence)
{ "type": "text_chunk", "content": "Chapter 2, Verse 47 of the Bhagavad Gita..." }

// Server → Client (status updates while processing)
{ "type": "status", "message": "Finding relevant verse..." }

// Server → Client (full text done)
{ "type": "text_complete", "verse_id": "gita-2-47", "message_id": "uuid" }

// Server → Client (audio ready, pushed async)
{ "type": "audio_ready", "url": "https://r2.../audio/uuid.mp3", "message_id": "uuid" }

// Server → Client (error)
{ "type": "error", "message": "Could not process request" }
```

---

## PHASE 5 — Mobile App
**Goal:** Working Android app with chat, voice, auth
**Directory:** `mobile/`

### Steps
1. Create Kotlin Android project (min SDK 26)
2. Add dependencies: Firebase Auth, Retrofit, OkHttp WebSocket, ExoPlayer, PostHog
3. Set up Firebase project, download google-services.json
4. Write phone OTP login screen
5. Write main chat screen:
   - Message list (RecyclerView)
   - Text input + send button
   - Microphone button for voice input
   - Audio playback per message (ExoPlayer)
6. Implement WebSocket client (OkHttp)
7. Implement streaming text display (append words as they arrive)
8. Implement voice recording → STT via Sarvam Vakyansh
9. Write saved verses screen
10. Write settings screen (language preference)
11. Implement FCM for push notifications

---

## ⛔ CHECKPOINT 3 — Mobile App Verification
**STOP HERE.**

### What to tell the human:
```
CHECKPOINT 3 REACHED — Mobile App Basic Flow Complete

Please install and test the APK:
  adb install mobile/app/build/outputs/apk/debug/app-debug.apk

Test this flow:
1. Open app → enter phone number → receive OTP → verify → land on chat screen
2. Type: "I don't know my purpose in life" → send
3. Watch streaming text appear
4. Wait for audio → tap play → hear Bulbul voice
5. Try voice input: tap mic → speak in Hindi → see transcription → receive response

Check:
- Does the OTP login work?
- Does text stream naturally?
- Does audio play correctly?
- Does voice input work?
- Is the UI clean and readable?

Reply 'CHECKPOINT 3 APPROVED' to continue to Phase 6 (Polish + Notifications).
```

---

## PHASE 6 — Polish
**Goal:** Daily verse notifications, caching, monitoring, content moderation

### Steps
1. Implement daily verse FCM notification (scheduled via Go cron)
2. Implement Redis query cache (cache full RAG response for 24h per query hash)
3. Write content moderation middleware — detect distress signals, route to safe response
4. Set up Grafana + Prometheus dashboards
5. Set up PostHog event tracking
6. Set up automated pg_dump → Backblaze B2 backup (daily cron)
7. Set up Qdrant snapshot backup
8. Performance test: simulate 50 concurrent users

---

## PHASE 7 — Production Readiness (When Ready to Go Live)
1. Harden Traefik config (rate limiting, CORS, headers)
2. Set up Cloudflare WAF rules
3. Final security audit (SQL injection, auth bypass, input validation)
4. Play Store listing preparation
5. Privacy policy + terms of service (mention AI-generated content disclaimer)
6. Load test with realistic traffic patterns
