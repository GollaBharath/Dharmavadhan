package handlers

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"time"

	"dharmaai/backend/internal/ai"
	"dharmaai/backend/internal/cache"
	"dharmaai/backend/internal/middleware"
	"dharmaai/backend/internal/storage"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ChatHandler handles all chat-related routes.
type ChatHandler struct {
	rag     *ai.RAGPipeline
	sarvam  *ai.SarvamClient
	pool    *pgxpool.Pool
	cache   *cache.Client
	storage *storage.R2Client
}

// NewChatHandler creates a ChatHandler with all dependencies.
func NewChatHandler(
	rag *ai.RAGPipeline,
	sarvam *ai.SarvamClient,
	pool *pgxpool.Pool,
	cache *cache.Client,
	r2 *storage.R2Client,
) *ChatHandler {
	return &ChatHandler{rag: rag, sarvam: sarvam, pool: pool, cache: cache, storage: r2}
}

// MessageRequest is the body for POST /api/chat/message.
type MessageRequest struct {
	Message   string `json:"message"`    // User's raw message (any language)
	SessionID string `json:"session_id"` // Optional — creates new session if empty
	Language  string `json:"language"`   // 2-letter code: "hi", "te", "en" etc.
}

// MessageResponse is returned from POST /api/chat/message.
type MessageResponse struct {
	SessionID   string `json:"session_id"`
	MessageID   string `json:"message_id"`
	Transcript  string `json:"transcript,omitempty"`
	Text        string `json:"text"`         // Response in user's language
	VerseID     string `json:"verse_id"`     // e.g. "gita-2-47"
	AudioURL    string `json:"audio_url"`    // R2 URL (if TTS succeeded)
	AudioBase64 string `json:"audio_base64"` // Base64 WAV for direct playback
	Source      string `json:"source"`       // "Bhagavad Gita" / "Ramayana" / "Mahabharata"
	Sanskrit    string `json:"sanskrit"`     // Sanskrit text if available
	LatencyMs   int64  `json:"latency_ms"`   // Total pipeline latency
}

// Message godoc
// POST /api/chat/message
// Full RAG pipeline: receive message → retrieve verse → LLM response → TTS audio
func (h *ChatHandler) Message(c *fiber.Ctx) error {
	start := time.Now()

	firebaseUID, ok := c.Locals("firebase_uid").(string)
	if !ok || firebaseUID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "authentication required"})
	}

	var req MessageRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	if req.Message == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "message cannot be empty"})
	}
	if len(req.Message) > 2000 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "message too long (max 2000 chars)"})
	}

	// Get language preference from DB if not provided
	userLang := req.Language
	if userLang == "" {
		userLang = h.getUserLanguage(c.Context(), firebaseUID)
	}

	// Resolve or create session
	sessionID := req.SessionID
	if sessionID == "" {
		sessionID = h.createSession(c.Context(), firebaseUID)
	}

	// Get moderation result from middleware
	modResult, _ := c.Locals("moderation").(*middleware.ModerationResult)
	isDistress := modResult != nil && modResult.IsDistress
	isMedical := modResult != nil && modResult.IsMedical

	// Load recent conversation history from Redis cache
	history := h.getConversationHistory(c.Context(), sessionID)
	recentVerseIDs := h.getRecentVerseIDs(c.Context(), sessionID, 3)

	// ─── Run RAG pipeline ─────────────────────────────────────────────────
	ragReq := ai.RAGRequest{
		UserMessage:         req.Message,
		UserLanguage:        userLang,
		ConversationHistory: history,
		RecentVerseIDs:      recentVerseIDs,
		IsDistress:          isDistress,
		IsMedical:           isMedical,
	}

	ragResult, err := h.rag.Run(c.Context(), ragReq)
	if err != nil {
		slog.Error("RAG pipeline failed", "err", err, "uid", firebaseUID)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "could not generate a response — please try again",
		})
	}

	// ─── Upload audio to R2 ────────────────────────────────────────────────
	audioURL := ""
	if ragResult.AudioBase64 != "" && h.storage != nil {
		audioURL, err = h.storage.UploadAudio(c.Context(), ragResult.AudioBase64, sessionID)
		if err != nil {
			slog.Warn("Audio upload failed — returning base64 directly", "err", err)
		}
	}

	// ─── Persist messages to DB ───────────────────────────────────────────
	var msgID string
	if h.pool != nil {
		msgID = h.persistMessages(c.Context(), sessionID, req.Message, ragResult, audioURL)
	}

	// ─── Update conversation cache ────────────────────────────────────────
	h.updateConversationHistory(c.Context(), sessionID, req.Message, ragResult.EnglishResponse)

	// ─── Build response ───────────────────────────────────────────────────
	resp := MessageResponse{
		SessionID: sessionID,
		MessageID: msgID,
		Text:      ragResult.TextResponse,
		VerseID:   ragResult.VerseID,
		AudioURL:  audioURL,
		LatencyMs: time.Since(start).Milliseconds(),
	}

	// Include audio base64 if no R2 URL (dev mode)
	if audioURL == "" && ragResult.AudioBase64 != "" {
		resp.AudioBase64 = ragResult.AudioBase64
	}

	if ragResult.TopChunk != nil {
		resp.Source = ragResult.TopChunk.Source
		resp.Sanskrit = ragResult.TopChunk.Sanskrit
	}

	slog.Info("Chat message served",
		"session", sessionID[:8],
		"latency_ms", resp.LatencyMs,
		"verse", resp.VerseID,
		"distress", isDistress,
	)

	return c.JSON(resp)
}

// ─── Helper methods ────────────────────────────────────────────────────────

func (h *ChatHandler) getUserLanguage(ctx context.Context, firebaseUID string) string {
	if h.pool == nil {
		return "en"
	}
	var lang string
	err := h.pool.QueryRow(ctx,
		`SELECT preferred_language FROM users WHERE firebase_uid = $1`,
		firebaseUID,
	).Scan(&lang)
	if err != nil || lang == "" {
		return "en"
	}
	return lang
}

func (h *ChatHandler) createSession(ctx context.Context, firebaseUID string) string {
	if h.pool == nil {
		return "dev-session-" + firebaseUID[:8]
	}
	var sessionID string
	err := h.pool.QueryRow(ctx, `
		INSERT INTO sessions (user_id)
		SELECT id FROM users WHERE firebase_uid = $1
		RETURNING id
	`, firebaseUID).Scan(&sessionID)
	if err != nil {
		slog.Error("Create session failed", "err", err)
		return "fallback-session"
	}
	return sessionID
}

func (h *ChatHandler) getConversationHistory(ctx context.Context, sessionID string) []ai.LLMMessage {
	if h.cache == nil {
		return nil
	}
	data, ok, _ := h.cache.GetSession(ctx, sessionID)
	if !ok || data == nil {
		return nil
	}
	var history []ai.LLMMessage
	_ = json.Unmarshal(data, &history)
	return history
}

func (h *ChatHandler) updateConversationHistory(ctx context.Context, sessionID, userMsg, assistantMsg string) {
	if h.cache == nil {
		return
	}
	history := h.getConversationHistory(ctx, sessionID)
	history = append(history,
		ai.LLMMessage{Role: "user", Content: userMsg},
		ai.LLMMessage{Role: "assistant", Content: assistantMsg},
	)
	// Keep last 10 messages (5 turns)
	if len(history) > 10 {
		history = history[len(history)-10:]
	}
	data, _ := json.Marshal(history)
	_ = h.cache.SetSession(ctx, sessionID, data, 2*time.Hour)
}

func (h *ChatHandler) persistMessages(
	ctx context.Context,
	sessionID, userMessage string,
	result *ai.RAGResponse,
	audioURL string,
) string {
	if h.pool == nil {
		return ""
	}

	// Store user message
	_, _ = h.pool.Exec(ctx, `
		INSERT INTO messages (session_id, role, content) VALUES ($1, 'user', $2)
	`, sessionID, userMessage)

	// Store assistant message + verse reference
	var msgID string
	err := h.pool.QueryRow(ctx, `
		INSERT INTO messages (session_id, role, content, verse_id, audio_url)
		VALUES ($1, 'assistant', $2, $3, $4)
		RETURNING id
	`, sessionID, result.TextResponse, result.VerseID, audioURL).Scan(&msgID)
	if err != nil {
		slog.Error("Persist message failed", "err", err)
	}

	// Update session last_active
	_, _ = h.pool.Exec(ctx, `UPDATE sessions SET last_active = NOW() WHERE id = $1`, sessionID)

	return msgID
}

// Sessions godoc
// GET /api/sessions
// Lists sessions for the authenticated user.
func (h *ChatHandler) Sessions(c *fiber.Ctx) error {
	firebaseUID, _ := c.Locals("firebase_uid").(string)

	if h.pool == nil {
		return c.JSON([]fiber.Map{})
	}

	rows, err := h.pool.Query(c.Context(), `
		SELECT s.id, s.created_at, s.last_active
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE u.firebase_uid = $1
		ORDER BY s.last_active DESC
		LIMIT 20
	`, firebaseUID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not load sessions"})
	}
	defer rows.Close()

	var sessions []fiber.Map
	for rows.Next() {
		var id string
		var createdAt, lastActive time.Time
		_ = rows.Scan(&id, &createdAt, &lastActive)
		sessions = append(sessions, fiber.Map{
			"id":          id,
			"created_at":  createdAt,
			"last_active": lastActive,
		})
	}

	return c.JSON(sessions)
}

// Voice godoc
// POST /api/chat/voice
// Receives multipart/form-data audio, transcodes to text via Sarvam STT.
func (h *ChatHandler) Voice(c *fiber.Ctx) error {
	start := time.Now()

	firebaseUID, ok := c.Locals("firebase_uid").(string)
	if !ok || firebaseUID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "authentication required"})
	}

	lang := c.FormValue("language", "auto")
	sessionID := c.FormValue("session_id", "")

	file, err := c.FormFile("audio")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "no audio file provided"})
	}

	f, err := file.Open()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to open audio file"})
	}
	defer f.Close()

	audioBytes, err := io.ReadAll(f)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to read audio file"})
	}
	if len(audioBytes) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empty audio file"})
	}
	if len(audioBytes) > 25*1024*1024 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "audio file too large (max 25MB)"})
	}

	transcript, err := h.sarvam.STT(c.Context(), audioBytes, file.Filename, lang)
	if err != nil {
		slog.Warn("Voice STT failed on first attempt", "err", err)
		transcript, err = h.sarvam.STT(c.Context(), audioBytes, file.Filename, lang)
		if err != nil {
			slog.Error("Voice STT failed", "err", err)
			return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"error": "speech-to-text failed"})
		}
	}
	transcript = strings.TrimSpace(transcript)
	if transcript == "" {
		slog.Error("Voice STT returned empty transcript")
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"error": "speech-to-text returned empty transcript"})
	}

	if sessionID == "" {
		sessionID = h.createSession(c.Context(), firebaseUID)
	}

	userLang := lang
	if userLang == "" || userLang == "auto" {
		userLang = h.getUserLanguage(c.Context(), firebaseUID)
	}

	isDistress := middleware.ContainsDistress(transcript)
	isMedical := containsProfessionalAdviceKeywords(transcript)
	history := h.getConversationHistory(c.Context(), sessionID)
	recentVerseIDs := h.getRecentVerseIDs(c.Context(), sessionID, 3)

	ragReq := ai.RAGRequest{
		UserMessage:         transcript,
		UserLanguage:        userLang,
		ConversationHistory: history,
		RecentVerseIDs:      recentVerseIDs,
		IsDistress:          isDistress,
		IsMedical:           isMedical,
	}

	ragResult, err := h.rag.Run(c.Context(), ragReq)
	if err != nil {
		slog.Error("Voice RAG pipeline failed", "err", err, "uid", firebaseUID)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "could not generate a response — please try again",
		})
	}

	audioURL := ""
	if ragResult.AudioBase64 != "" && h.storage != nil {
		audioURL, err = h.storage.UploadAudio(c.Context(), ragResult.AudioBase64, sessionID)
		if err != nil {
			slog.Warn("Voice audio upload failed — returning base64 directly", "err", err)
		}
	}

	var msgID string
	if h.pool != nil {
		msgID = h.persistMessages(c.Context(), sessionID, transcript, ragResult, audioURL)
	}

	h.updateConversationHistory(c.Context(), sessionID, transcript, ragResult.EnglishResponse)

	resp := MessageResponse{
		SessionID:  sessionID,
		MessageID:  msgID,
		Transcript: transcript,
		Text:       ragResult.TextResponse,
		VerseID:    ragResult.VerseID,
		AudioURL:   audioURL,
		LatencyMs:  time.Since(start).Milliseconds(),
	}

	if audioURL == "" && ragResult.AudioBase64 != "" {
		resp.AudioBase64 = ragResult.AudioBase64
	}

	if ragResult.TopChunk != nil {
		resp.Source = ragResult.TopChunk.Source
		resp.Sanskrit = ragResult.TopChunk.Sanskrit
	}

	slog.Info("Voice message served",
		"session", sessionID[:min(8, len(sessionID))],
		"latency_ms", resp.LatencyMs,
		"verse", resp.VerseID,
		"distress", isDistress,
	)

	return c.JSON(resp)
}

func containsProfessionalAdviceKeywords(text string) bool {
	lower := strings.ToLower(text)
	keywords := []string{"medicine", "doctor", "lawyer", "legal", "invest", "stock market", "loan"}
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func (h *ChatHandler) getRecentVerseIDs(ctx context.Context, sessionID string, limit int) []string {
	if h.pool == nil || sessionID == "" || limit <= 0 {
		return nil
	}

	rows, err := h.pool.Query(ctx, `
		SELECT verse_id
		FROM messages
		WHERE session_id = $1
		  AND role = 'assistant'
		  AND verse_id IS NOT NULL
		  AND verse_id <> ''
		ORDER BY created_at DESC
		LIMIT $2
	`, sessionID, limit)
	if err != nil {
		slog.Warn("Failed to load recent verse ids", "session", sessionID, "err", err)
		return nil
	}
	defer rows.Close()

	seen := make(map[string]struct{}, limit)
	ids := make([]string, 0, limit)
	for rows.Next() {
		var verseID string
		if scanErr := rows.Scan(&verseID); scanErr != nil {
			continue
		}
		verseID = strings.TrimSpace(verseID)
		if verseID == "" {
			continue
		}
		if _, exists := seen[verseID]; exists {
			continue
		}
		seen[verseID] = struct{}{}
		ids = append(ids, verseID)
	}

	return ids
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
