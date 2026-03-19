# Tech Stack — Dharma AI

## Mobile
| Component | Choice | Notes |
|---|---|---|
| Language | Kotlin | Android only, no iOS initially |
| Auth | Firebase Auth | Phone OTP — mandatory for Indian users |
| Push Notifications | Firebase Cloud Messaging (FCM) | Daily verse, re-engagement |
| Realtime | WebSocket client | For streaming text + audio delivery |
| HTTP | Retrofit | For REST calls |
| Audio Playback | ExoPlayer | For Bulbul TTS audio |
| Voice Recording | Android AudioRecord API | For STT input |

## Backend
| Component | Choice | Notes |
|---|---|---|
| Language | Go | Low latency, excellent concurrency |
| Framework | Fiber | Fast, Express-like, minimal overhead |
| WebSockets | Gorilla WebSocket | Persistent connections per user session |
| Job Queue | Asynq | Redis-backed async jobs (for voice gen) |
| Cache | Redis | Session cache + query result cache |
| Database | PostgreSQL | Users, chat history, saved verses |
| Reverse Proxy | Traefik | SSL termination, rate limiting, routing |
| DNS/CDN/DDoS | Cloudflare | Hides home server IP, free SSL, CDN |

## AI Stack
| Component | Choice | Notes |
|---|---|---|
| LLM | Sarvam AI (Saaras/Sarvam-2B) | Main reasoning, response generation |
| Translation | Sarvam AI Translate API | Input → Hindi/English, output → user lang |
| TTS | Sarvam Bulbul | Indian voice audio generation |
| STT | Sarvam Vakyansh | Voice input transcription |
| Embeddings | IndicBERT (ai4bharat) | Self-hosted FastAPI sidecar in Python |
| Vector DB | Qdrant | Stores embedded sacred text chunks |
| Corpus | Bhagavad Gita + Ramayana + Mahabharata | See 03_DATA_PIPELINE.md |

## Storage & Infrastructure
| Component | Choice | Notes |
|---|---|---|
| Audio Storage | Cloudflare R2 | Cache generated Bulbul audio files |
| DB Backups | Backblaze B2 | Automated daily pg_dump + Qdrant snapshots |
| Deployment | Home server (initial) | Move to AWS/VPS when traffic grows |

## Observability
| Component | Choice | Notes |
|---|---|---|
| Infra Monitoring | Grafana + Prometheus | Go has native Prometheus support |
| Product Analytics | PostHog | Self-hostable, track user queries, drop-off |

## RAM Budget (Home Server ~8GB)
| Service | Estimated RAM |
|---|---|
| Go backend | ~50MB |
| PostgreSQL | ~300MB |
| Redis | ~100MB |
| Qdrant | ~500MB |
| IndicBERT FastAPI | ~800MB–1GB |
| Traefik | ~30MB |
| Grafana + Prometheus | ~300MB |
| OS + buffer | ~1GB |
| **Total** | **~3.5–4GB** ✅ comfortable on 8GB |

## Port Map (Local)
| Service | Port |
|---|---|
| Go Fiber backend | 8080 |
| IndicBERT FastAPI | 8001 |
| Qdrant HTTP | 6333 |
| PostgreSQL | 5432 |
| Redis | 6379 |
| Traefik dashboard | 8090 |
| Grafana | 3000 |

## Environment Variables Needed
```
# Sarvam AI
SARVAM_API_KEY=

# Firebase
FIREBASE_PROJECT_ID=
FIREBASE_SERVICE_ACCOUNT_JSON=

# PostgreSQL
POSTGRES_DSN=postgres://user:pass@localhost:5432/dharmaai

# Redis
REDIS_URL=redis://localhost:6379

# Qdrant
QDRANT_URL=http://localhost:6333
QDRANT_COLLECTION=sacred_texts

# IndicBERT sidecar
EMBEDDING_SERVICE_URL=http://localhost:8001

# Cloudflare R2
R2_ACCOUNT_ID=
R2_ACCESS_KEY=
R2_SECRET_KEY=
R2_BUCKET=dharmaai-audio

# Backblaze B2
B2_KEY_ID=
B2_APP_KEY=
B2_BUCKET=dharmaai-backups

# App
JWT_SECRET=
APP_ENV=development
```
