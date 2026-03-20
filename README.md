# Dharma AI — Indian Devotional Chatbot

A mobile app that acts as a spiritual guide, helping users find answers to life questions through relevant verses from Indian sacred texts (Bhagavad Gita, Ramayana, Mahabharata). Users can ask questions via text or voice in multiple Indian languages, and receive responses with verse citations, explanations, and life guidance.

## Features

- Multi-language support (Hindi, Telugu, Tamil, Kannada, Bengali, English)
- Voice-first interaction (speech-to-text and text-to-speech)
- RAG-based retrieval from sacred texts
- Real-time streaming responses via WebSocket
- Phone OTP authentication
- Save favorite verses
- Daily verse notifications

## Tech Stack

**Mobile:** Kotlin (Android), Firebase Auth, WebSocket, Retrofit, ExoPlayer
**Backend:** Go (Fiber), PostgreSQL, Redis, Asynq
**AI Stack:** Sarvam AI (LLM, TTS, STT, Translation), IndicBERT (Embeddings), Qdrant (Vector DB)
**Infrastructure:** Docker Compose, Traefik, Cloudflare R2

## Prerequisites

Before you begin, ensure you have the following installed:

- **Docker & Docker Compose** (v3.8+)
- **Go** (1.25.0+)
- **Python** (3.10+)
- **Node.js** (optional, for mobile development tools)
- **Android Studio** (for mobile app development)
- **Git**

### Required API Keys

- [Sarvam AI API Key](https://dashboard.sarvam.ai)
- Firebase Project (for authentication)
- Cloudflare R2 account (for audio storage)
- Backblaze B2 account (for backups)

## Project Structure

```
.
├── backend/              # Go Fiber backend API
│   ├── cmd/             # Command entry points (main.go)
│   ├── internal/        # Internal packages (handlers, middleware, AI, etc.)
│   ├── Makefile        # Build and run commands
│   └── go.mod          # Go dependencies
├── data-pipeline/        # Python scripts for data ingestion
│   ├── raw/             # Original downloaded texts
│   ├── processed/       # Cleaned and chunked data
│   └── requirements.txt # Python dependencies
├── embedding-service/    # IndicBERT FastAPI service
│   ├── main.py          # FastAPI app
│   └── requirements.txt # Python dependencies
├── mobile/              # Android Kotlin app
│   └── app/            # Main app module
├── infra/              # Infrastructure configs
│   └── docker-compose.yml
└── agent-context/      # Project documentation

```

## Setup Instructions

### 1. Clone the Repository

```bash
git clone <repository-url>
cd Dharmavadhan
```

### 2. Set Up Python Virtual Environment

Create and activate a virtual environment to isolate Python dependencies:

```bash
# Create virtual environment
python3 -m venv venv

# Activate it (Linux/Mac)
source venv/bin/activate

# Activate it (Windows)
# venv\Scripts\activate
```

Your terminal prompt should now show `(venv)` indicating the virtual environment is active. All Python packages will be installed in this isolated environment.

**Important:** Always activate the virtual environment before running Python scripts or installing packages.

### 3. Configure Environment Variables

Copy the example environment file and fill in your credentials:

```bash
cp .env.example .env
```

Edit `.env` and add your API keys:

```bash
# Sarvam AI
SARVAM_API_KEY=your_sarvam_api_key

# Firebase
FIREBASE_PROJECT_ID=your_firebase_project_id
FIREBASE_SERVICE_ACCOUNT_JSON='{"type":"service_account",...}'

# PostgreSQL (use these default values for local development)
POSTGRES_DSN=postgres://dharmaai:dharmaai_dev@localhost:5433/dharmaai

# Redis
REDIS_URL=redis://localhost:6379

# Qdrant
QDRANT_URL=http://localhost:6333
QDRANT_COLLECTION=sacred_texts

# IndicBERT sidecar
EMBEDDING_SERVICE_URL=http://localhost:8001

# Cloudflare R2
R2_ACCOUNT_ID=your_account_id
R2_ACCESS_KEY=your_access_key
R2_SECRET_KEY=your_secret_key
R2_BUCKET=dharmaai-audio
R2_ENDPOINT=https://<ACCOUNT_ID>.r2.cloudflarestorage.com

# Backblaze B2
B2_KEY_ID=your_b2_key_id
B2_APP_KEY=your_b2_app_key
B2_BUCKET=dharmaai-backups

# App
JWT_SECRET=your_random_secret_key_here
APP_ENV=development
PORT=8080
```

### 4. Start Infrastructure Services

Start PostgreSQL, Redis, Qdrant, and Traefik using Docker Compose:

```bash
cd infra
docker-compose up -d
```

Verify all services are running:

```bash
docker-compose ps
```

All services should show as "healthy" or "running".

### 5. Set Up the Data Pipeline

The data pipeline downloads, cleans, chunks, and loads sacred texts into Qdrant.

**Make sure your virtual environment is activated** (`source venv/bin/activate`).

```bash
cd ../data-pipeline

# Install Python dependencies
pip install -r requirements.txt

# Download source texts
python download_sources.py

# Clean the texts
python clean.py

# Chunk into smaller segments
python chunk.py
```

### 6. Start the Embedding Service

The embedding service uses IndicBERT to generate embeddings for text.

**Make sure your virtual environment is activated** (`source venv/bin/activate`).

```bash
cd ../embedding-service

# Install dependencies
pip install -r requirements.txt

# Start the FastAPI service
uvicorn main:app --host 0.0.0.0 --port 8001
```

Keep this terminal open. The service will run on `http://localhost:8001`.

### 7. Load Data into Qdrant

In a new terminal, **activate the virtual environment** (`source venv/bin/activate`), then load the processed chunks into Qdrant:

```bash
cd data-pipeline
python embed_and_load.py
```

This will:

- Generate embeddings for all chunks using IndicBERT
- Load them into Qdrant vector database

Verify the data is loaded:

```bash
python test_retrieval.py
```

### 8. Start the Go Backend

```bash
cd ../backend

# Install Go dependencies
go mod download

# Run the backend
go run cmd/main.go

# Or use the Makefile
make dev
```

The backend will start on `http://localhost:8080`.

### 9. Set Up the Mobile App

Open Android Studio and:

1. Open the `mobile` directory as a project
2. Wait for Gradle sync to complete
3. Update `app/src/main/res/values/strings.xml` with your backend URL:
   ```xml
   <string name="api_base_url">http://10.0.2.2:8080</string>
   ```
   (Note: `10.0.2.2` is the Android emulator's way to access `localhost`)
4. Connect an Android device or start an emulator
5. Run the app

## Running the Application

### Development Mode

Run all services in separate terminals:

```bash
# Terminal 1: Infrastructure
cd infra && docker-compose up

# Terminal 2: Embedding Service (activate venv first!)
source venv/bin/activate
cd embedding-service && uvicorn main:app --host 0.0.0.0 --port 8001

# Terminal 3: Backend
cd backend && go run cmd/main.go

# Terminal 4: Mobile (Android Studio)
# Run the app from Android Studio
```

### Testing the Backend

Test the end-to-end flow:

```bash
cd backend
python test_e2e.py
```

### Accessing Services

- Backend API: http://localhost:8080
- Embedding Service: http://localhost:8001
- Qdrant Dashboard: http://localhost:6333/dashboard
- Traefik Dashboard: http://localhost:8090
- PostgreSQL: localhost:5433

## Port Reference

| Service           | Port                    |
| ----------------- | ----------------------- |
| Go Backend        | 8080                    |
| IndicBERT FastAPI | 8001                    |
| Qdrant HTTP       | 6333                    |
| Qdrant gRPC       | 6334                    |
| PostgreSQL        | 5433 (mapped from 5432) |
| Redis             | 6379                    |
| Traefik Dashboard | 8090                    |

## Troubleshooting

### Docker Services Won't Start

Check if ports are already in use:

```bash
sudo lsof -i :5433  # PostgreSQL
sudo lsof -i :6379  # Redis
sudo lsof -i :6333  # Qdrant
```

### Embedding Service Fails

Ensure you have enough RAM (IndicBERT requires ~800MB-1GB). Check the service logs:

```bash
# If running in terminal, check the output
# Or check system resources:
htop
```

### Backend Can't Connect to Services

Verify all services are healthy:

```bash
cd infra
docker-compose ps
```

Check backend logs for connection errors and ensure `.env` file has correct connection strings.

### Mobile App Can't Connect to Backend

- For Android Emulator: Use `http://10.0.2.2:8080`
- For Physical Device: Use your computer's local IP (e.g., `http://192.168.1.100:8080`)
- Ensure backend is running and accessible

### Data Not Loading into Qdrant

1. Check embedding service is running: `curl http://localhost:8001/health`
2. Check Qdrant is running: `curl http://localhost:6333/healthz`
3. Re-run the data pipeline: `python embed_and_load.py`

## Development

### Adding New Sacred Texts

1. Add raw JSON to `data-pipeline/raw/`
2. Update `clean.py` to handle the new format
3. Run the pipeline: `clean.py` → `chunk.py` → `embed_and_load.py`

### Making Backend Changes

The backend uses hot reload with `air` (optional):

```bash
cd backend
go install github.com/air-verse/air@latest
air
```

Or manually restart after changes:

```bash
go run cmd/main.go
# or
make dev
```

## License

[Add your license here]

## Contributing

[Add contribution guidelines here]
