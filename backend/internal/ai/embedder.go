package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// EmbedderClient calls the local IndicBERT FastAPI service.
type EmbedderClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewEmbedderClient creates a client pointing at the IndicBERT sidecar.
func NewEmbedderClient(baseURL string) *EmbedderClient {
	return &EmbedderClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

type embedRequest struct {
	Text string `json:"text"`
}

type embedResponse struct {
	Embedding  []float32 `json:"embedding"`
	Model      string    `json:"model"`
	Dimensions int       `json:"dimensions"`
}

// Embed encodes text into a 768-dimensional float32 vector.
func (e *EmbedderClient) Embed(ctx context.Context, text string) ([]float32, error) {
	if text == "" {
		return nil, fmt.Errorf("embed: text cannot be empty")
	}

	body, err := json.Marshal(embedRequest{Text: text})
	if err != nil {
		return nil, fmt.Errorf("embed: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/embed", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("embed: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embed: http call failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("embed: read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embed: service returned %d: %s", resp.StatusCode, string(respBytes))
	}

	var result embedResponse
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return nil, fmt.Errorf("embed: unmarshal response: %w", err)
	}

	slog.Debug("Embedded text", "dims", result.Dimensions, "model", result.Model)
	return result.Embedding, nil
}

// Health checks if the embedding service is up.
func (e *EmbedderClient) Health(ctx context.Context) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, e.baseURL+"/health", nil)
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("embedder health: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("embedder health returned %d", resp.StatusCode)
	}
	return nil
}
