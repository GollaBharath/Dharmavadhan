# Project Structure — Dharma AI

## Repository Layout
```
dharma-ai/
├── agent-context/          ← You are here. Read all files before starting.
├── data-pipeline/          ← Phase 1: Python scripts for corpus ingestion
├── backend/                ← Phase 2-4: Go backend
├── embedding-service/      ← Phase 3: Python FastAPI for IndicBERT
├── mobile/                 ← Phase 5: Kotlin Android app
├── infra/                  ← Docker compose, Traefik config, Prometheus config
└── docs/                   ← Architecture diagrams, API docs
```

---

## Backend Go Structure
```
backend/
├── cmd/
│   └── main.go                    ← Entry point
├── internal/
│   ├── config/
│   │   └── config.go              ← Load env vars, validate
│   ├── db/
│   │   ├── postgres.go            ← Connection pool
│   │   └── migrations/
│   │       └── 001_initial.sql
│   ├── cache/
│   │   ├── redis.go               ← Redis connection
│   │   └── query_cache.go         ← Cache RAG responses
│   ├── auth/
│   │   └── firebase.go            ← Verify Firebase JWT
│   ├── ai/
│   │   ├── sarvam.go              ← Sarvam API client
│   │   ├── embedder.go            ← IndicBERT sidecar client
│   │   ├── qdrant.go              ← Vector search
│   │   ├── rag.go                 ← Full RAG pipeline
│   │   └── prompt.go              ← System prompt, templates
│   ├── storage/
│   │   └── r2.go                  ← Cloudflare R2 audio storage
│   ├── jobs/
│   │   ├── voice_job.go           ← Asynq job definition
│   │   └── worker.go              ← Asynq worker
│   ├── ws/
│   │   ├── hub.go                 ← WebSocket connection manager
│   │   ├── client.go              ← Per-connection handler
│   │   └── handler.go             ← HTTP → WebSocket upgrade
│   ├── handlers/
│   │   ├── health.go              ← GET /health
│   │   ├── auth.go                ← POST /auth/verify
│   │   ├── chat.go                ← POST /chat/message (test, no auth)
│   │   ├── verses.go              ← GET /verses/saved, POST /verses/save
│   │   └── dev.go                 ← Dev-only test endpoints (disable in prod)
│   └── middleware/
│       ├── auth.go                ← Firebase JWT middleware
│       ├── moderation.go          ← Distress detection
│       └── ratelimit.go           ← Per-user rate limiting
├── go.mod
├── go.sum
└── Makefile
```

---

## Embedding Service Structure
```
embedding-service/
├── main.py                 ← FastAPI app
├── requirements.txt
└── Dockerfile
```

---

## Data Pipeline Structure
```
data-pipeline/
├── raw/                    ← Downloaded source files (gitignored)
├── processed/              ← Cleaned, chunked JSON files
├── clean.py                ← Normalize and clean raw text
├── chunk.py                ← Split into structured chunks
├── tag.py                  ← Auto-tag with themes
├── embed_and_load.py       ← Embed with IndicBERT, load to Qdrant
├── test_retrieval.py       ← Verify retrieval quality
└── requirements.txt
```

---

## Infra Structure
```
infra/
├── docker-compose.yml          ← All services for local dev
├── docker-compose.prod.yml     ← Production overrides
├── traefik/
│   ├── traefik.yml             ← Traefik static config
│   └── dynamic/
│       └── routes.yml          ← Route rules
└── prometheus/
    └── prometheus.yml          ← Scrape config
```

---

## Go Module Name
`dharmaai/backend`

## Key Go Dependencies
```
go get github.com/gofiber/fiber/v2
go get github.com/gofiber/websocket/v2
go get github.com/jackc/pgx/v5
go get github.com/redis/go-redis/v9
go get github.com/hibiken/asynq
go get github.com/qdrant/go-client
go get firebase.google.com/go/v4
go get github.com/prometheus/client_golang/prometheus
go get github.com/aws/aws-sdk-go-v2  ← for R2 (S3-compatible)
go get github.com/joho/godotenv
```

---

## Makefile Commands to Implement
```makefile
.PHONY: dev build test migrate

dev:          ## Start all services + backend in dev mode
build:        ## Build Go binary
test:         ## Run Go tests
migrate:      ## Run DB migrations
embed-dev:    ## Start embedding service (Python)
qdrant-up:    ## Start Qdrant via Docker
infra-up:     ## Start all infra (postgres, redis, qdrant, traefik)
infra-down:   ## Stop all infra
```

---

## Mobile Structure
```
mobile/
└── app/
    └── src/main/
        ├── kotlin/com/dharmaai/
        │   ├── MainActivity.kt
        │   ├── auth/
        │   │   └── PhoneAuthActivity.kt
        │   ├── chat/
        │   │   ├── ChatActivity.kt
        │   │   ├── ChatAdapter.kt
        │   │   ├── ChatViewModel.kt
        │   │   └── WebSocketManager.kt
        │   ├── voice/
        │   │   └── VoiceRecorder.kt
        │   ├── verses/
        │   │   └── SavedVersesActivity.kt
        │   └── settings/
        │       └── SettingsActivity.kt
        └── res/
            └── layout/
                ├── activity_chat.xml
                ├── item_message_user.xml
                └── item_message_assistant.xml
```
