# Quick Reference Cheatsheet

## Where Am I? What Do I Do Next?
Read 02_BUILD_PHASES.md and find the first incomplete phase.

## Checkpoint Sequence
```
Phase 1 (Data) → ⛔ CHECKPOINT 1 → Phase 2 (Backend) → Phase 3 (AI Pipeline) 
→ ⛔ CHECKPOINT 2 → Phase 4 (Realtime) → Phase 5 (Mobile) 
→ ⛔ CHECKPOINT 3 → Phase 6 (Polish)
```

## Key Files at a Glance
| File | What's in it |
|---|---|
| 00_PROJECT_OVERVIEW.md | What we're building, why |
| 01_TECH_STACK.md | Every tool, every choice, RAM budget |
| 02_BUILD_PHASES.md | Exact steps + checkpoint messages |
| 03_DATA_PIPELINE.md | How to get and process sacred texts |
| 04_SARVAM_API.md | All Sarvam endpoints with request/response examples |
| 05_PROJECT_STRUCTURE.md | Folder layout, Go module structure |
| 06_AGENT_RULES.md | Must-follow rules, done criteria, Docker compose |

## Most Common Commands You'll Need
```bash
# Start infra
docker compose -f infra/docker-compose.yml up -d

# Run embedding service
cd embedding-service && uvicorn main:app --host 0.0.0.0 --port 8001

# Run backend
cd backend && go run cmd/main.go

# Run data pipeline
cd data-pipeline && python embed_and_load.py

# Test retrieval
cd data-pipeline && python test_retrieval.py

# Test backend
curl http://localhost:8080/health
```

## Sarvam API Quick Reference
- Base URL: `https://api.sarvam.ai`
- Auth header: `api-subscription-key: YOUR_KEY`
- Translate: `POST /translate`
- TTS: `POST /text-to-speech`  
- STT: `POST /speech-to-text`
- LLM: `POST /v1/chat/completions` (OpenAI-compatible)
- Lang detect: `POST /language-identification`

## IndicBERT Quick Reference
- Model: `ai4bharat/indic-bert`
- Embedding dim: 768
- Self-hosted FastAPI on port 8001
- Endpoint: `POST /embed` with body `{"text": "..."}`

## Qdrant Quick Reference
- Collection name: `sacred_texts`
- Vector size: 768 (IndicBERT)
- Distance: Cosine
- HTTP API: `http://localhost:6333`
- Go client: `github.com/qdrant/go-client`

## Distress Keywords (Always Handle Safely)
`suicide, kill myself, end my life, can't go on, no reason to live, want to die, self harm`
→ Route to safe response + append iCall number: 9152987821

## Sacred Text Chunk ID Format
- Gita: `gita-{chapter}-{verse}` e.g. `gita-2-47`
- Ramayana: `ramayana-{kanda}-{chunk_n}` e.g. `ramayana-ayodhya-42`  
- Mahabharata: `mahabharata-{parva}-{chunk_n}` e.g. `mahabharata-shanti-17`
