package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"dharmaai/backend/internal/ai"
	"dharmaai/backend/internal/storage"
	"dharmaai/backend/internal/ws"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
)

const TaskVoiceGenerate = "voice:generate"

// VoicePayload is the Asynq task payload for TTS generation.
type VoicePayload struct {
	SessionID    string `json:"session_id"`
	MessageID    string `json:"message_id"`
	TextResponse string `json:"text_response"` // text to convert to audio
	LangCode     string `json:"lang_code"`     // BCP-47 e.g. "hi-IN"
}

// NewVoiceTask creates an Asynq task for async TTS generation.
func NewVoiceTask(payload VoicePayload) (*asynq.Task, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("voice task: marshal: %w", err)
	}
	return asynq.NewTask(TaskVoiceGenerate, data), nil
}

// VoiceHandler processes the voice:generate task.
type VoiceHandler struct {
	sarvam  *ai.SarvamClient
	storage *storage.R2Client
	hub     *ws.Hub
	pool    *pgxpool.Pool
}

// NewVoiceHandler creates a VoiceHandler with all dependencies.
func NewVoiceHandler(sarvam *ai.SarvamClient, r2 *storage.R2Client, hub *ws.Hub, pool *pgxpool.Pool) *VoiceHandler {
	return &VoiceHandler{sarvam: sarvam, storage: r2, hub: hub, pool: pool}
}

// ProcessTask implements asynq.Handler.
func (h *VoiceHandler) ProcessTask(ctx context.Context, t *asynq.Task) error {
	var payload VoicePayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("voice job: unmarshal: %w", err)
	}

	slog.Info("Voice job started", "session", payload.SessionID[:8], "msg", payload.MessageID)

	// Generate TTS audio
	audioBase64, err := h.sarvam.TTS(ctx, payload.TextResponse, payload.LangCode)
	if err != nil {
		return fmt.Errorf("voice job: TTS: %w", err)
	}
	if audioBase64 == "" {
		slog.Warn("Voice job: TTS returned empty audio — skipping upload")
		return nil
	}

	// Upload to R2
	var audioURL string
	if h.storage != nil {
		audioURL, err = h.storage.UploadAudio(ctx, audioBase64, payload.SessionID)
		if err != nil {
			slog.Warn("Voice job: R2 upload failed", "err", err)
			// Fall through — still notify client via WS if connected
		}
	}

	// Update message record in DB
	if h.pool != nil && payload.MessageID != "" && audioURL != "" {
		_, _ = h.pool.Exec(ctx,
			`UPDATE messages SET audio_url = $1 WHERE id = $2`,
			audioURL, payload.MessageID,
		)
	}

	// Push audio_ready to WebSocket if client is still connected
	if h.hub != nil {
		url := audioURL
		if url == "" && audioBase64 != "" {
			url = "data:audio/wav;base64," + audioBase64
		}
		h.hub.Send(payload.SessionID, ws.OutboundMessage{
			Type:      ws.MsgAudioReady,
			URL:       url,
			MessageID: payload.MessageID,
		})
	}

	slog.Info("Voice job complete", "session", payload.SessionID[:8], "url", audioURL[:min(40, len(audioURL))])
	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
