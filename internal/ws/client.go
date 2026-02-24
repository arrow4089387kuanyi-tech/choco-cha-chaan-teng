package ws

import (
	"encoding/json"
	"log"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 4096 // 限制單條訊息最大 4KB，防止惡意大封包
)

// Client 代表一個 WebSocket 連線的用戶端
type Client struct {
	Hub      *Hub
	Conn     *websocket.Conn
	Send     chan []byte
	UserID   string
	MatchID        string // 追蹤目前進行中的對局
	GameMode       string // "hk", "sichuan", "tw"
	DisconnectedAt *time.Time // 記錄斷線時間，超時轉交 AI
}

// InboundMessage 用戶端送入的訊息格式
type InboundMessage struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// GameActionPayload 遊戲動作的酬載結構
type GameActionPayload struct {
	Amount   float64 `json:"amount"`
	TargetID string  `json:"target_id"`
}

// OutboundMessage 伺服器送出的訊息格式
type OutboundMessage struct {
	Type    string      `json:"type"`
	Payload interface{} `json:"payload"`
}

// ReadPump 從 WebSocket 連線持續讀取訊息
func (c *Client) ReadPump() {
	defer func() {
		now := time.Now()
		c.DisconnectedAt = &now
		c.Hub.Unregister <- c
		c.Conn.Close()
	}()

	c.Conn.SetReadLimit(maxMessageSize)
	c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error {
		c.Conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, message, err := c.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("[WS] 非預期的連線關閉: %v", err)
			}
			break
		}

		var inMsg InboundMessage
		if err := json.Unmarshal(message, &inMsg); err != nil {
			log.Printf("[WS] 使用者 %s 傳送的訊息格式無效", c.UserID)
			continue
		}

		if inMsg.Type == "" {
			continue
		}

		HandleClientMessage(c, inMsg)
	}
}

// WritePump 向 WebSocket 連線持續寫入訊息，並定期發送 Ping
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.Conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.Send:
			c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := c.Conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)

			if err := w.Close(); err != nil {
				return
			}
		case <-ticker.C:
			c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
