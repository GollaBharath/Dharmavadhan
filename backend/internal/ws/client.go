package ws

import (
	"encoding/json"
	"log/slog"
	"time"

	"github.com/gofiber/websocket/v2"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 8192 // 8KB max inbound message
	sendBufferSize = 64   // outbound message buffer per client
)

// InboundMessage is a message received FROM the mobile client.
type InboundMessage struct {
	Type     string `json:"type"`     // "message" | "ping"
	Content  string `json:"content"`  // user's text
	Language string `json:"language"` // "en", "hi", "te" etc.
}

// OutboundMessage is sent TO the mobile client.
type OutboundMessage struct {
	Type      string `json:"type"`                 // see protocol below
	Content   string `json:"content,omitempty"`    // text_chunk / status text
	VerseID   string `json:"verse_id,omitempty"`   // text_complete
	MessageID string `json:"message_id,omitempty"` // text_complete / audio_ready
	URL       string `json:"url,omitempty"`        // audio_ready
	Error     string `json:"error,omitempty"`      // error
}

// Message types (server → client)
const (
	MsgStatus       = "status"        // processing update
	MsgTextChunk    = "text_chunk"    // streaming text fragment
	MsgTextComplete = "text_complete" // full text done
	MsgAudioReady   = "audio_ready"   // audio URL available
	MsgError        = "error"         // pipeline error
	MsgPong         = "pong"          // keepalive response
)

// Client represents a single WebSocket connection.
type Client struct {
	hub       *Hub
	conn      *websocket.Conn
	sessionID string
	userUID   string
	send      chan OutboundMessage

	// Injected handler — called when an inbound message arrives
	onMessage func(sessionID, userUID string, msg InboundMessage)
}

// NewClient constructs a client (not yet reading/writing).
func NewClient(hub *Hub, conn *websocket.Conn, sessionID, userUID string, onMessage func(string, string, InboundMessage)) *Client {
	return &Client{
		hub:       hub,
		conn:      conn,
		sessionID: sessionID,
		userUID:   userUID,
		send:      make(chan OutboundMessage, sendBufferSize),
		onMessage: onMessage,
	}
}

// Run starts the read and write pumps. Blocks until the connection closes.
func (c *Client) Run() {
	c.hub.Register(c)
	defer func() {
		c.hub.Unregister(c)
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	// Write pump in goroutine
	go c.writePump()

	// Read pump (blocks)
	c.readPump()
}

// readPump reads inbound messages from the WebSocket connection.
func (c *Client) readPump() {
	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err,
				websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				slog.Warn("WS unexpected close", "session", c.sessionID[:8], "err", err)
			}
			break
		}

		var msg InboundMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			c.send <- OutboundMessage{Type: MsgError, Error: "invalid message format"}
			continue
		}

		switch msg.Type {
		case "ping":
			c.send <- OutboundMessage{Type: MsgPong}
		case "message":
			if msg.Content == "" {
				c.send <- OutboundMessage{Type: MsgError, Error: "content cannot be empty"}
				continue
			}
			go c.onMessage(c.sessionID, c.userUID, msg)
		default:
			c.send <- OutboundMessage{Type: MsgError, Error: "unknown message type"}
		}
	}
}

// writePump writes outbound messages to the WebSocket connection.
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteJSON(msg); err != nil {
				slog.Warn("WS write error", "session", c.sessionID[:8], "err", err)
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// close signals the write pump to shut down.
func (c *Client) close() {
	close(c.send)
}
