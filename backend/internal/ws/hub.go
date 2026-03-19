package ws

import (
	"log/slog"
	"sync"
)

// Hub maintains the set of active WebSocket clients and broadcasts messages.
// Each session has exactly one client connection.
type Hub struct {
	mu      sync.RWMutex
	clients map[string]*Client // sessionID → client
}

// NewHub creates an initialized Hub.
func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]*Client),
	}
}

// Register adds a client to the hub.
func (h *Hub) Register(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	// If there's an existing connection for the same session, close it
	if existing, ok := h.clients[client.sessionID]; ok {
		slog.Warn("Replacing existing WS connection", "session", client.sessionID[:8])
		existing.close()
	}

	h.clients[client.sessionID] = client
	slog.Info("WS client registered", "session", client.sessionID[:8], "total", len(h.clients))
}

// Unregister removes a client from the hub.
func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if c, ok := h.clients[client.sessionID]; ok && c == client {
		delete(h.clients, client.sessionID)
		slog.Info("WS client unregistered", "session", client.sessionID[:8], "total", len(h.clients))
	}
}

// Send pushes a message to a specific session's client.
// Returns false if the session has no active connection.
func (h *Hub) Send(sessionID string, msg OutboundMessage) bool {
	h.mu.RLock()
	client, ok := h.clients[sessionID]
	h.mu.RUnlock()

	if !ok {
		return false
	}

	select {
	case client.send <- msg:
		return true
	default:
		// Channel full — client is too slow, drop message
		slog.Warn("WS send buffer full — dropping message", "session", sessionID[:8])
		return false
	}
}

// ActiveCount returns the number of connected clients.
func (h *Hub) ActiveCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}
