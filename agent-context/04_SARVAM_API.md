# Sarvam AI API Reference

## Base URL
https://api.sarvam.ai

## Authentication
Header: `api-subscription-key: YOUR_API_KEY`
Get your key at: https://dashboard.sarvam.ai

---

## 1. Translate API
**POST /translate**

Translates between Indian languages and English.

```json
// Request
{
  "input": "मुझे अपने काम में बहुत तनाव है",
  "source_language_code": "hi-IN",
  "target_language_code": "en-IN",
  "speaker_gender": "Female",
  "mode": "formal",
  "model": "mayura:v1",
  "enable_preprocessing": false
}

// Response
{
  "translated_text": "I am very stressed in my work"
}
```

### Language Codes
| Language | Code |
|---|---|
| Hindi | hi-IN |
| Telugu | te-IN |
| Tamil | ta-IN |
| Kannada | kn-IN |
| Bengali | bn-IN |
| Malayalam | ml-IN |
| Marathi | mr-IN |
| Gujarati | gu-IN |
| Punjabi | pa-IN |
| English | en-IN |

### Auto-detect source language
Set `source_language_code: "auto"` to detect automatically.

---

## 2. Text-to-Speech (Bulbul)
**POST /text-to-speech**

```json
// Request
{
  "inputs": ["यह एक परीक्षण वाक्य है।"],
  "target_language_code": "hi-IN",
  "speaker": "meera",
  "pitch": 0,
  "pace": 1.0,
  "loudness": 1.5,
  "speech_sample_rate": 22050,
  "enable_preprocessing": false,
  "model": "bulbul:v1"
}

// Response
{
  "audios": ["base64_encoded_wav_string"]
}
```

### Available Speakers
- `meera` — female, warm
- `pavithra` — female, clear
- `maitreyi` — female, calm
- `arvind` — male, deep
- `amol` — male, clear
- `amartya` — male, authoritative

**Recommendation for this app:** Use `arvind` or `amartya` for a wise, elder male voice.
Or `meera` for a warm maternal voice. Consider letting users choose.

---

## 3. Speech-to-Text (Vakyansh / Saaras)
**POST /speech-to-text**

```json
// Request (multipart/form-data)
{
  "file": <audio_file>,           // WAV or MP3
  "model": "saaras:v1",
  "language_code": "hi-IN",      // or "auto" for detection
  "with_timestamps": false,
  "with_disfluencies": false
}

// Response
{
  "transcript": "मुझे अपने जीवन का उद्देश्य नहीं पता",
  "language_code": "hi-IN"
}
```

---

## 4. LLM API (Sarvam-2B / text generation)
**POST /v1/chat/completions** (OpenAI-compatible format)

```json
// Request
{
  "model": "sarvam-2b-v0.5",
  "messages": [
    {
      "role": "system",
      "content": "You are Dharma, a wise spiritual guide..."
    },
    {
      "role": "user", 
      "content": "Here are relevant verses:\n\n[VERSE]\nSource: Bhagavad Gita, Chapter 2, Verse 47\n...\n\nUser question: I am stressed about my job"
    }
  ],
  "max_tokens": 500,
  "temperature": 0.7,
  "stream": false
}

// Response (OpenAI-compatible)
{
  "choices": [
    {
      "message": {
        "role": "assistant",
        "content": "..."
      }
    }
  ]
}
```

### Streaming
Set `"stream": true` for streaming responses.
Response will be SSE (Server-Sent Events) stream.
In Go, read the stream and forward chunks via WebSocket.

---

## 5. Language Identification
**POST /language-identification**

```json
// Request
{
  "input": "నా జీవితంలో చాలా ఒత్తిడి ఉంది",
  "model": "lid:v1"
}

// Response
{
  "language_code": "te-IN",
  "language": "Telugu",
  "script": "Telugu"
}
```

Use this when user's language preference is set to "auto".

---

## Go Client Structure

```go
// backend/internal/ai/sarvam.go

type SarvamClient struct {
    apiKey     string
    httpClient *http.Client
    baseURL    string
}

func NewSarvamClient(apiKey string) *SarvamClient {
    return &SarvamClient{
        apiKey:     apiKey,
        httpClient: &http.Client{Timeout: 30 * time.Second},
        baseURL:    "https://api.sarvam.ai",
    }
}

// Methods to implement:
// - Translate(text, sourceLang, targetLang string) (string, error)
// - TextToSpeech(text, lang, speaker string) ([]byte, error)
// - SpeechToText(audioData []byte, lang string) (string, error)
// - Complete(messages []Message, systemPrompt string) (string, error)
// - DetectLanguage(text string) (string, error)
```

---

## Error Handling
- 429: Rate limit — implement exponential backoff
- 401: Bad API key
- 422: Invalid language code or input too long

## Rate Limits (Free Tier)
Check current limits at dashboard.sarvam.ai — roughly:
- ~100 requests/minute on free tier
- For prototype, implement simple Redis-based rate tracking
- Cache TTS results aggressively (same verse text = same audio)

## Cost Saving Tips
1. Cache translated versions of verse responses (they don't change)
2. Cache TTS audio by (text_hash + language + speaker) — store in R2, reuse URL
3. The most common queries will repeat — cache the full RAG response in Redis
