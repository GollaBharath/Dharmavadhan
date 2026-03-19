# Project: Dharma AI — Indian Devotional Chatbot

## What We're Building
A mobile app that acts as a spiritual guide. Users ask life questions (via text or voice),
the app retrieves relevant verses from Indian sacred texts (Bhagavad Gita, Ramayana, Mahabharata)
and responds with the verse + explanation + life guidance.

## Core Philosophy
- Verses come FIRST, guidance comes from the text — not from the LLM's opinion
- Responses must be reverent, culturally accurate, never misquote scripture
- Multi-language: users can speak/type in Hindi, Telugu, Tamil, Kannada, Bengali, etc.
- Voice-first: responses are read aloud in a warm Indian voice

## The User Flow
1. User opens app, logs in via phone OTP
2. User types OR speaks their question (in any Indian language or English)
3. App sends to backend
4. Backend: translates → embeds → retrieves verse → generates response → TTS audio
5. App receives streaming text + audio, displays and plays it
6. User can save verses, get daily verse notifications

## Tech Stack Summary
See 01_TECH_STACK.md for full details.

## Build Order
See 02_BUILD_PHASES.md for the exact sequence to follow.

## Human Verification Checkpoints
The agent MUST stop and wait for human approval at these points:
1. ✅ CHECKPOINT 1: After data pipeline is complete (corpus ingested into Qdrant)
2. ✅ CHECKPOINT 2: After backend + AI pipeline is working end-to-end
3. ✅ CHECKPOINT 3: After mobile app basic flow works
See 02_BUILD_PHASES.md for exact checkpoint criteria.

## Key Constraints
- Home server deployment initially (low RAM budget ~8GB total)
- Android only (no iOS yet)
- No fine-tuning — use RAG only
- Sarvam AI for all Indian language needs (translate, TTS, STT, LLM)
- IndicBERT for embeddings (self-hosted Python FastAPI sidecar)
- Go backend (Fiber framework)
- Never use Claude API — Sarvam AI is the LLM backbone
