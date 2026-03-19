package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

const ragCacheTTL = 24 * time.Hour

// CachedRAGResult is what we store in Redis for repeated queries.
type CachedRAGResult struct {
	EnglishResponse string `json:"english_response"`
	VerseID         string `json:"verse_id"`
	Source          string `json:"source"`
}

// GetRAG retrieves a cached RAG result.
func (c *Client) GetRAG(ctx context.Context, queryHash string) (*CachedRAGResult, bool, error) {
	raw, ok, err := c.Get(ctx, "rag:"+queryHash)
	if err != nil || !ok {
		return nil, ok, err
	}

	var result CachedRAGResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, false, fmt.Errorf("rag cache: unmarshal: %w", err)
	}

	return &result, true, nil
}

// SetRAG stores a RAG result in Redis.
func (c *Client) SetRAG(ctx context.Context, queryHash string, result *CachedRAGResult) error {
	data, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("rag cache: marshal: %w", err)
	}
	return c.Set(ctx, "rag:"+queryHash, string(data), ragCacheTTL)
}

// GetSession retrieves the recent conversation messages for a session.
func (c *Client) GetSession(ctx context.Context, sessionID string) ([]byte, bool, error) {
	raw, ok, err := c.Get(ctx, "session:"+sessionID)
	if err != nil || !ok {
		return nil, ok, err
	}
	return []byte(raw), true, nil
}

// SetSession stores session context in Redis.
func (c *Client) SetSession(ctx context.Context, sessionID string, data []byte, ttl time.Duration) error {
	return c.Set(ctx, "session:"+sessionID, string(data), ttl)
}
