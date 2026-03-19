# Agent Rules & Constraints

## The Golden Rule
Read ALL files in agent-context/ before writing a single line of code.

---

## Mandatory Behavior

### 1. Follow the Phase Order
- Never jump ahead to a later phase
- Each phase builds on the previous
- If something in an earlier phase is broken, fix it before moving on

### 2. Checkpoint Behavior (CRITICAL)
When you reach a CHECKPOINT in 02_BUILD_PHASES.md:
- STOP completely
- Print the exact checkpoint message specified in the build phases file
- Wait for the human to reply with approval (e.g., "CHECKPOINT 1 APPROVED")
- Do NOT continue building until approved
- If the human reports issues, fix them and re-present for verification

### 3. Test As You Build
- After each major function/module, write a test or a quick manual verification
- Don't accumulate untested code — catch bugs early
- For the data pipeline, print stats at every step (how many chunks, any errors)

### 4. Never Deviate from the Tech Stack
The stack is finalized. Do not:
- Suggest replacing Go with another language
- Use Claude API (we use Sarvam AI)
- Use a different vector DB than Qdrant
- Use a different embedding model than IndicBERT
- Add new dependencies without good reason

### 5. Environment Variables
- Never hardcode API keys or secrets
- Always read from environment variables
- Provide a `.env.example` file with all required vars (empty values)

### 6. Error Handling
- Every external API call (Sarvam, Qdrant, R2) must have error handling
- Log errors with context (which service, what input caused the error)
- Return graceful errors to the user (never expose internal errors)

### 7. RAM Awareness (Home Server)
- We have ~8GB RAM total on the home server
- IndicBERT loads ~800MB–1GB — load it ONCE at startup, keep in memory
- Qdrant should use memory-mapped storage for large collections
- Don't spawn unnecessary processes

---

## Code Quality Standards

### Go
- Use structured logging (log/slog — Go standard library)
- Handle context cancellation for all goroutines
- Use connection pooling for PostgreSQL (pgx pool, not single connection)
- Graceful shutdown: catch SIGTERM, drain active requests

### Python
- Type hints on all functions
- Simple is better — this is a sidecar service, not a framework
- Requirements.txt with pinned versions

### Kotlin
- Use coroutines for async operations (not callbacks)
- ViewModel + LiveData/StateFlow pattern
- Handle network errors gracefully (show user-friendly messages)

---

## Sensitive Handling Rules

### Distress Detection (Content Moderation)
When a user message contains any of these signals, route to safe response mode:
```
Keywords: "suicide", "kill myself", "end my life", "can't go on", 
          "no reason to live", "want to die", "self harm"
```

Safe response mode:
1. Retrieve a verse about courage, light, and not giving up (tag: "courage" or "grief")
2. Append to response: "आप अकेले नहीं हैं। कृपया किसी विश्वासपात्र से बात करें।
   iCall helpline: 9152987821 (India)"
3. Log the session ID (not the content) for awareness

### No Medical/Legal/Financial Advice
If question contains: "medicine", "doctor", "lawyer", "legal", "invest", "stock", "loan"
Add disclaimer: "For this kind of guidance, please consult a qualified professional.
Here is what our sacred texts say about this situation..."

---

## Docker Compose for Full Local Stack

Create this at `infra/docker-compose.yml`:

```yaml
version: '3.8'

services:
  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_DB: dharmaai
      POSTGRES_USER: dharmaai
      POSTGRES_PASSWORD: dharmaai_dev
    ports:
      - "5432:5432"
    volumes:
      - postgres_data:/var/lib/postgresql/data

  redis:
    image: redis:7-alpine
    ports:
      - "6379:6379"
    volumes:
      - redis_data:/data

  qdrant:
    image: qdrant/qdrant:latest
    ports:
      - "6333:6333"
    volumes:
      - qdrant_data:/qdrant/storage

  traefik:
    image: traefik:v3
    command:
      - "--api.dashboard=true"
      - "--providers.docker=true"
      - "--entrypoints.web.address=:80"
    ports:
      - "80:80"
      - "8090:8080"  # Traefik dashboard
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro

volumes:
  postgres_data:
  redis_data:
  qdrant_data:
```

---

## What "Done" Looks Like for Each Phase

### Phase 1 Done:
- `python data-pipeline/test_retrieval.py` runs and shows relevant verses
- Qdrant has 4000+ chunks loaded
- All 20 test queries return at least one clearly relevant verse

### Phase 2 Done:
- `curl http://localhost:8080/health` returns `{"status":"ok"}`
- PostgreSQL migrations ran successfully
- Docker compose brings up all infra cleanly

### Phase 3 Done:
- `curl -X POST http://localhost:8080/dev/chat -d '{"message":"..."}'` returns verse + text + audio URL
- Audio URL is accessible and plays correctly
- Hindi input works (translated correctly)

### Phase 4 Done:
- WebSocket connection established from wscat or test client
- Text streams word-by-word
- Audio URL arrives after text via separate WebSocket message

### Phase 5 Done:
- APK installs and runs on Android device/emulator
- Phone OTP login works
- Can send message, receive streaming text, play audio
- Voice input captured and transcribed

### Phase 6 Done:
- Daily verse notification fires at configured time
- Grafana dashboard shows request latency, error rate
- Redis cache working (second identical query returns from cache, much faster)
