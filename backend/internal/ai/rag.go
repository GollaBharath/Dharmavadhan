package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"dharmaai/backend/internal/cache"
	"dharmaai/backend/internal/middleware"
)

// RAGPipeline is the full query → retrieval → LLM response pipeline.
type RAGPipeline struct {
	embedder *EmbedderClient
	qdrant   *QdrantClient
	sarvam   *SarvamClient
	cache    *cache.Client // nullable — skips caching if nil
}

// NewRAGPipeline creates the pipeline with all components.
func NewRAGPipeline(
	embedder *EmbedderClient,
	qdrant *QdrantClient,
	sarvam *SarvamClient,
	cache *cache.Client,
) *RAGPipeline {
	return &RAGPipeline{
		embedder: embedder,
		qdrant:   qdrant,
		sarvam:   sarvam,
		cache:    cache,
	}
}

// RAGRequest is input to the pipeline.
type RAGRequest struct {
	UserMessage         string       // raw user input (any language)
	UserLanguage        string       // 2-letter code e.g. "hi", "te", "en"
	ConversationHistory []LLMMessage // last N messages for context
	RecentVerseIDs      []string     // recent verse IDs from this session to avoid repeats
	IsDistress          bool         // set by moderation middleware
	IsMedical           bool         // set by moderation middleware
}

// RAGResponse is the pipeline output.
type RAGResponse struct {
	TextResponse    string           // LLM response in user's language
	EnglishResponse string           // intermediate English response
	TopChunk        *RetrievedChunk  // primary matched verse
	AllChunks       []RetrievedChunk // all retrieved chunks
	VerseID         string           // e.g. "gita-2-47"
	AudioBase64     string           // base64 WAV from TTS
	Latency         map[string]int64 // ms per stage
}

// Run executes the full RAG pipeline:
// translate → embed → search → build prompt → LLM → translate back → TTS
func (r *RAGPipeline) Run(ctx context.Context, req RAGRequest) (*RAGResponse, error) {
	start := time.Now()
	latency := make(map[string]int64)
	result := &RAGResponse{Latency: latency}

	userLangBCP47 := LangCodeToBCP47(req.UserLanguage)

	// ─── Stage 1: Language detection (if not set) ──────────────────────────
	if req.UserLanguage == "" || req.UserLanguage == "unknown" {
		t := time.Now()
		detected, err := r.sarvam.DetectLanguage(ctx, req.UserMessage)
		if err == nil && detected != "" {
			userLangBCP47 = detected
		}
		latency["lang_detect_ms"] = time.Since(t).Milliseconds()
	}

	// ─── Stage 2: Translate input → English ────────────────────────────────
	t := time.Now()
	englishQuery := req.UserMessage
	if userLangBCP47 != "en-IN" {
		translated, err := r.sarvam.Translate(ctx, req.UserMessage, userLangBCP47, "en-IN")
		if err != nil {
			slog.Warn("Translation failed — using original text", "err", err)
		} else {
			englishQuery = translated
		}
	}
	latency["translate_in_ms"] = time.Since(t).Milliseconds()
	slog.Debug("Translated query", "english", englishQuery[:min(50, len(englishQuery))])

	// ─── Stage 3: Check Redis cache ────────────────────────────────────────
	cacheKey := fmt.Sprintf("rag:%x", strings.ToLower(strings.TrimSpace(englishQuery)))
	if r.cache != nil && !req.IsDistress && len(req.RecentVerseIDs) == 0 {
		if cached, ok, _ := r.cache.Get(ctx, cacheKey); ok {
			var cachedResponse RAGResponse
			if err := json.Unmarshal([]byte(cached), &cachedResponse); err == nil {
				cachedResponse.EnglishResponse = sanitizeLLMOutput(cachedResponse.EnglishResponse)
				cachedResponse.TextResponse = sanitizeLLMOutput(cachedResponse.TextResponse)
				slog.Info("RAG cache hit", "key", cacheKey[:min(16, len(cacheKey))])
				// Still need to translate cached English response to user language
				if userLangBCP47 != "en-IN" {
					translated, err := r.sarvam.Translate(ctx, cachedResponse.EnglishResponse, "en-IN", userLangBCP47)
					if err == nil {
						cachedResponse.TextResponse = sanitizeLLMOutput(translated)
					}
				} else {
					cachedResponse.TextResponse = cachedResponse.EnglishResponse
				}
				return &cachedResponse, nil
			}
		}
	}

	// ─── Stage 4: Embed the English query ──────────────────────────────────
	t = time.Now()
	vector, err := r.embedder.Embed(ctx, englishQuery)
	if err != nil {
		return nil, fmt.Errorf("rag: embed query: %w", err)
	}
	latency["embed_ms"] = time.Since(t).Milliseconds()

	// ─── Stage 5: Qdrant vector search ─────────────────────────────────────
	t = time.Now()
	scoreThreshold := 0.70
	chunks, err := r.qdrant.Search(ctx, vector, 3, scoreThreshold)
	if err != nil {
		slog.Error("Qdrant search failed", "err", err)
		chunks = nil // proceed without retrieval
	}

	// If nothing above threshold, retry with lower threshold
	if len(chunks) == 0 {
		chunks, _ = r.qdrant.Search(ctx, vector, 3, 0.50)
	}
	chunks = reorderChunksByRecentVerseIDs(chunks, req.RecentVerseIDs)
	latency["search_ms"] = time.Since(t).Milliseconds()
	slog.Info("Retrieved chunks", "count", len(chunks))

	result.AllChunks = chunks
	if len(chunks) > 0 {
		result.TopChunk = &chunks[0]
		result.VerseID = chunks[0].ID
	}

	// ─── Stage 6: Build prompt + call LLM ─────────────────────────────────
	t = time.Now()
	messages := BuildRAGPrompt(englishQuery, chunks, req.ConversationHistory, req.IsDistress)

	englishResponse, err := r.sarvam.Complete(ctx, messages)
	if err != nil {
		slog.Warn("LLM completion failed — using verse text as fallback", "err", err)
		// Dev fallback: return the retrieved verse with basic framing
		if len(chunks) > 0 {
			c := chunks[0]
			englishResponse = fmt.Sprintf(
				"From the %s:\n\n%s\n\n%s",
				c.Source, c.English,
				func() string {
					if c.LifeApplication != "" {
						return c.LifeApplication
					}
					if c.Context != "" {
						return c.Context
					}
					return "May this verse bring you clarity and peace."
				}(),
			)
			// For distress, always include the helpline
			if req.IsDistress {
				englishResponse = "You are not alone. The sacred texts remind us that every soul has infinite worth and this darkness shall pass.\n\n" +
					englishResponse +
					"\n\nPlease talk to someone you trust. iCall helpline: 9152987821"
			}
		} else {
			englishResponse = "I am Dharma, your spiritual companion. The sacred texts of India hold wisdom for every moment of life. Please ask me about the Bhagavad Gita, Ramayana, or Mahabharata."
		}
	}
	englishResponse = sanitizeLLMOutput(englishResponse)
	latency["llm_ms"] = time.Since(t).Milliseconds()
	result.EnglishResponse = englishResponse

	// Medical/legal disclaimer
	if req.IsMedical {
		englishResponse += "\n\n*Note: For medical, legal, or financial matters, please consult a qualified professional.*"
	}

	// ─── Stage 7: Translate response → user language ───────────────────────
	t = time.Now()
	finalResponse := englishResponse
	if userLangBCP47 != "en-IN" {
		translated, err := r.sarvam.Translate(ctx, englishResponse, "en-IN", userLangBCP47)
		if err != nil {
			slog.Warn("Response translation failed — returning English", "err", err)
		} else {
			finalResponse = sanitizeLLMOutput(translated)
		}
	}
	latency["translate_out_ms"] = time.Since(t).Milliseconds()
	result.TextResponse = finalResponse

	// ─── Stage 8: TTS — audio generation ──────────────────────────────────
	t = time.Now()
	audioBase64, err := r.sarvam.TTS(ctx, finalResponse, userLangBCP47)
	if err != nil {
		slog.Warn("TTS generation failed — returning text only", "err", err)
	}
	latency["tts_ms"] = time.Since(t).Milliseconds()
	result.AudioBase64 = audioBase64

	// ─── Cache the result ──────────────────────────────────────────────────
	if r.cache != nil && !req.IsDistress && len(req.RecentVerseIDs) == 0 {
		if data, err := json.Marshal(result); err == nil {
			_ = r.cache.Set(ctx, cacheKey, string(data), 24*time.Hour)
		}
	}

	latency["total_ms"] = time.Since(start).Milliseconds()
	slog.Info("RAG pipeline complete",
		"total_ms", latency["total_ms"],
		"chunks", len(chunks),
		"verse", result.VerseID,
	)

	return result, nil
}

// moderation result extractor (reads from fiber context via middleware)
func getModeration(mod interface{}) (isDistress bool, isMedical bool) {
	if mod == nil {
		return false, false
	}
	if m, ok := mod.(*middleware.ModerationResult); ok {
		return m.IsDistress, m.IsMedical
	}
	return false, false
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var thinkBlockPattern = regexp.MustCompile(`(?is)<think>.*?</think>`)

func sanitizeLLMOutput(text string) string {
	if text == "" {
		return text
	}
	cleaned := thinkBlockPattern.ReplaceAllString(text, "")
	cleaned = strings.TrimSpace(cleaned)
	return cleaned
}

func reorderChunksByRecentVerseIDs(chunks []RetrievedChunk, recentVerseIDs []string) []RetrievedChunk {
	if len(chunks) < 2 || len(recentVerseIDs) == 0 {
		return chunks
	}

	recent := make(map[string]struct{}, len(recentVerseIDs))
	for _, id := range recentVerseIDs {
		trimmed := strings.TrimSpace(strings.ToLower(id))
		if trimmed != "" {
			recent[trimmed] = struct{}{}
		}
	}
	if len(recent) == 0 {
		return chunks
	}

	firstID := strings.ToLower(strings.TrimSpace(chunks[0].ID))
	if _, seen := recent[firstID]; !seen {
		return chunks
	}

	for i := 1; i < len(chunks); i++ {
		id := strings.ToLower(strings.TrimSpace(chunks[i].ID))
		if _, seen := recent[id]; seen {
			continue
		}
		chunks[0], chunks[i] = chunks[i], chunks[0]
		break
	}

	return chunks
}
