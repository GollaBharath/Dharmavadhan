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

// QdrantClient searches the sacred_texts collection.
type QdrantClient struct {
	baseURL    string
	collection string
	httpClient *http.Client
}

// NewQdrantClient creates a Qdrant search client.
func NewQdrantClient(baseURL, collection string) *QdrantClient {
	return &QdrantClient{
		baseURL:    baseURL,
		collection: collection,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

// RetrievedChunk is a single result from Qdrant.
type RetrievedChunk struct {
	ID             string   `json:"id"`
	Score          float64  `json:"score"`
	Source         string   `json:"source"`
	Book           string   `json:"book"`
	Chapter        *int     `json:"chapter,omitempty"`
	Verse          *int     `json:"verse,omitempty"`
	KandaOrParva   string   `json:"kanda_or_parva,omitempty"`
	DisplaySection string   `json:"display_section,omitempty"`
	Sanskrit       string   `json:"sanskrit,omitempty"`
	Transliteration string  `json:"transliteration,omitempty"`
	English        string   `json:"english"`
	Themes         []string `json:"themes"`
	Context        string   `json:"context,omitempty"`
	LifeApplication string  `json:"life_application,omitempty"`
}

type qdrantSearchRequest struct {
	Vector     []float32 `json:"vector"`
	Limit      int       `json:"limit"`
	ScoreThreshold float64 `json:"score_threshold"`
	WithPayload bool      `json:"with_payload"`
}

type qdrantSearchResponse struct {
	Result []struct {
		ID      interface{}            `json:"id"`
		Score   float64                `json:"score"`
		Payload map[string]interface{} `json:"payload"`
	} `json:"result"`
	Status string `json:"status"`
}

// Search performs a vector similarity search in Qdrant.
// Per spec: top 3 results, score threshold 0.7
func (q *QdrantClient) Search(ctx context.Context, vector []float32, limit int, scoreThreshold float64) ([]RetrievedChunk, error) {
	if limit <= 0 {
		limit = 3
	}
	if scoreThreshold <= 0 {
		scoreThreshold = 0.7
	}

	reqBody := qdrantSearchRequest{
		Vector:         vector,
		Limit:          limit,
		ScoreThreshold: scoreThreshold,
		WithPayload:    true,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("qdrant search: marshal: %w", err)
	}

	url := fmt.Sprintf("%s/collections/%s/points/search", q.baseURL, q.collection)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("qdrant search: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := q.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("qdrant search: http: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("qdrant search returned %d: %s", resp.StatusCode, string(respBytes))
	}

	var result qdrantSearchResponse
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return nil, fmt.Errorf("qdrant search: unmarshal: %w", err)
	}

	var chunks []RetrievedChunk
	for _, r := range result.Result {
		p := r.Payload
		payloadID := getString(p, "id")
		if payloadID == "" {
			payloadID = fmt.Sprintf("%v", r.ID)
		}
		chunk := RetrievedChunk{
			ID:     payloadID,
			Score:  r.Score,
			Source: getString(p, "source"),
			Book:   getString(p, "book"),
			English: getString(p, "english"),
			Sanskrit: getString(p, "sanskrit"),
			Transliteration: getString(p, "transliteration"),
			Context: getString(p, "context"),
			LifeApplication: getString(p, "life_application"),
			KandaOrParva: getString(p, "kanda_or_parva"),
			DisplaySection: getString(p, "display_section"),
			Themes: getStringSlice(p, "themes"),
		}
		chunks = append(chunks, chunk)
	}

	slog.Debug("Qdrant search", "results", len(chunks), "threshold", scoreThreshold)
	return chunks, nil
}

func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func getStringSlice(m map[string]interface{}, key string) []string {
	if v, ok := m[key]; ok {
		if arr, ok := v.([]interface{}); ok {
			var result []string
			for _, item := range arr {
				if s, ok := item.(string); ok {
					result = append(result, s)
				}
			}
			return result
		}
	}
	return nil
}
