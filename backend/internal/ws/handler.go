package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"dharmaai/backend/internal/ai"
	"dharmaai/backend/internal/cache"
	"dharmaai/backend/internal/middleware"
	"dharmaai/backend/internal/storage"

	"github.com/gofiber/fiber/v2"
	gws "github.com/gofiber/websocket/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Handler upgrades HTTP connections to WebSocket and manages the lifecycle.
type Handler struct {
	hub     *Hub
	rag     *ai.RAGPipeline
	pool    *pgxpool.Pool
	cache   *cache.Client
	storage *storage.R2Client
}

// NewHandler creates a WebSocket handler with all required dependencies.
func NewHandler(hub *Hub, rag *ai.RAGPipeline, pool *pgxpool.Pool, c *cache.Client, r2 *storage.R2Client) *Handler {
	return &Handler{hub: hub, rag: rag, pool: pool, cache: c, storage: r2}
}

// Upgrade checks if the request is a WebSocket upgrade (middleware).
func Upgrade(c *fiber.Ctx) error {
	if gws.IsWebSocketUpgrade(c) {
		return c.Next()
	}
	return fiber.ErrUpgradeRequired
}

// Connect is the actual WebSocket handler after upgrade.
// Route: GET /ws/chat
func (h *Handler) Connect(c *gws.Conn) {
	sessionID, _ := c.Locals("session_id").(string)
	userUID, _ := c.Locals("firebase_uid").(string)

	if sessionID == "" && len(userUID) >= 8 {
		sessionID = "session-" + userUID[:8]
	} else if sessionID == "" {
		sessionID = "session-dev"
	}

	slog.Info("WS connection established", "session", sessionID[:min(8, len(sessionID))], "uid", userUID)

	client := NewClient(h.hub, c, sessionID, userUID, h.handleMessage)
	client.Run()
}

// handleMessage is called (in a goroutine) when a user sends a message over WebSocket.
func (h *Handler) handleMessage(sessionID, userUID string, msg InboundMessage) {
	ctx := context.Background()

	h.hub.Send(sessionID, OutboundMessage{Type: MsgStatus, Content: "Searching the sacred texts..."})

	isDistress := middleware.ContainsDistress(msg.Content)

	h.hub.Send(sessionID, OutboundMessage{Type: MsgStatus, Content: "Finding relevant verse..."})

	ragReq := ai.RAGRequest{
		UserMessage:  msg.Content,
		UserLanguage: msg.Language,
		IsDistress:   isDistress,
	}
	ragReq.RecentVerseIDs = h.getRecentVerseIDs(ctx, sessionID, 3)

	// Load conversation history from Redis
	if h.cache != nil {
		if data, ok, _ := h.cache.GetSession(ctx, sessionID); ok {
			var history []ai.LLMMessage
			_ = json.Unmarshal(data, &history)
			ragReq.ConversationHistory = history
		}
	}

	h.hub.Send(sessionID, OutboundMessage{Type: MsgStatus, Content: "Crafting guidance from the scriptures..."})

	result, err := h.rag.Run(ctx, ragReq)
	if err != nil {
		slog.Error("WS RAG pipeline error", "session", sessionID, "err", err)
		h.hub.Send(sessionID, OutboundMessage{Type: MsgError, Error: "Could not process your request. Please try again."})
		return
	}

	// Stream text in sentence-level chunks
	for _, sentence := range splitIntoSentences(result.TextResponse) {
		h.hub.Send(sessionID, OutboundMessage{Type: MsgTextChunk, Content: sentence})
	}

	// Persist to DB and get message ID
	var msgID string
	if h.pool != nil {
		msgID = h.persistWsMessages(ctx, sessionID, userUID, msg.Content, result)
	}

	h.hub.Send(sessionID, OutboundMessage{Type: MsgTextComplete, VerseID: result.VerseID, MessageID: msgID})

	// Upload audio to R2 asynchronously, then notify client
	if result.AudioBase64 != "" {
		if h.storage != nil {
			go func() {
				audioURL, err := h.storage.UploadAudio(ctx, result.AudioBase64, sessionID)
				if err != nil {
					slog.Warn("WS audio upload failed", "err", err)
					// Fall back to inline data URI in dev or storage failures.
					h.hub.Send(sessionID, OutboundMessage{
						Type:      MsgAudioReady,
						URL:       "data:audio/wav;base64," + result.AudioBase64,
						MessageID: msgID,
					})
					return
				}

				if audioURL == "" {
					slog.Info("WS audio upload returned empty URL — using data URI fallback")
					h.hub.Send(sessionID, OutboundMessage{
						Type:      MsgAudioReady,
						URL:       "data:audio/wav;base64," + result.AudioBase64,
						MessageID: msgID,
					})
					return
				}

				h.hub.Send(sessionID, OutboundMessage{Type: MsgAudioReady, URL: audioURL, MessageID: msgID})
				if h.pool != nil && msgID != "" {
					_, _ = h.pool.Exec(ctx, `UPDATE messages SET audio_url = $1 WHERE id = $2`, audioURL, msgID)
				}
			}()
		} else {
			// Dev: send base64 data URI directly
			h.hub.Send(sessionID, OutboundMessage{
				Type:      MsgAudioReady,
				URL:       "data:audio/wav;base64," + result.AudioBase64,
				MessageID: msgID,
			})
		}
	}

	// Update Redis conversation history
	if h.cache != nil {
		h.updateSessionHistory(ctx, sessionID, msg.Content, result.EnglishResponse)
	}
}

func (h *Handler) persistWsMessages(ctx context.Context, sessionID, userUID, userMsg string, result *ai.RAGResponse) string {
	_, _ = h.pool.Exec(ctx, `
		INSERT INTO sessions (id, user_id)
		SELECT $1, id FROM users WHERE firebase_uid = $2
		ON CONFLICT (id) DO UPDATE SET last_active = NOW()
	`, sessionID, userUID)

	_, _ = h.pool.Exec(ctx, `INSERT INTO messages (session_id, role, content) VALUES ($1, 'user', $2)`, sessionID, userMsg)

	var msgID string
	_ = h.pool.QueryRow(ctx, `
		INSERT INTO messages (session_id, role, content, verse_id)
		VALUES ($1, 'assistant', $2, $3) RETURNING id
	`, sessionID, result.TextResponse, result.VerseID).Scan(&msgID)

	return msgID
}

func (h *Handler) updateSessionHistory(ctx context.Context, sessionID, userMsg, assistantMsg string) {
	data, ok, _ := h.cache.GetSession(ctx, sessionID)
	var history []ai.LLMMessage
	if ok && data != nil {
		_ = json.Unmarshal(data, &history)
	}
	history = append(history,
		ai.LLMMessage{Role: "user", Content: userMsg},
		ai.LLMMessage{Role: "assistant", Content: assistantMsg},
	)
	if len(history) > 10 {
		history = history[len(history)-10:]
	}
	encoded, _ := json.Marshal(history)
	_ = h.cache.SetSession(ctx, sessionID, encoded, 2*time.Hour)
}

// splitIntoSentences splits text at sentence boundaries for streaming.
func splitIntoSentences(text string) []string {
	var sentences []string
	current := ""
	runes := []rune(text)
	for i, ch := range runes {
		current += string(ch)
		if (ch == '.' || ch == '?' || ch == '!' || ch == '\n') && i < len(runes)-1 {
			sentences = append(sentences, current)
			current = ""
		}
	}
	if current != "" {
		sentences = append(sentences, current)
	}
	return sentences
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (h *Handler) getRecentVerseIDs(ctx context.Context, sessionID string, limit int) []string {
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
		slog.Warn("WS recent verse lookup failed", "session", sessionID, "err", err)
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
