package ws

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/gorilla/websocket"
)

// Upgrader 公開的 WebSocket 升級器，含 Origin 白名單檢查
var Upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		allowedOrigins := os.Getenv("ALLOWED_ORIGINS")
		if allowedOrigins == "" {
			return true
		}
		origin := r.Header.Get("Origin")
		for _, allowed := range strings.Split(allowedOrigins, ",") {
			if strings.TrimSpace(allowed) == origin {
				return true
			}
		}
		log.Printf("[安全] 拒絕來自不明 Origin 的 WebSocket 連線: %s", origin)
		return false
	},
}

// Hub 管理所有活躍的 WebSocket 用戶端並廣播訊息
type Hub struct {
	Clients    map[string]*Client
	Broadcast  chan []byte
	Register   chan *Client
	Unregister chan *Client
	Mu         sync.RWMutex
}

// GlobalHub 全域 Hub 實例，供管理儀表板查詢連線數
var GlobalHub *Hub

// NewHub 建立新的 Hub 實例
func NewHub() *Hub {
	h := &Hub{
		Broadcast:  make(chan []byte),
		Register:   make(chan *Client),
		Unregister: make(chan *Client),
		Clients:    make(map[string]*Client),
	}
	GlobalHub = h
	return h
}

// Run 啟動 Hub 的事件迴圈（應在獨立 goroutine 中執行）
func (h *Hub) Run() {
	for {
		select {
		case client := <-h.Register:
			h.Mu.Lock()
			if existing, ok := h.Clients[client.UserID]; ok {
				close(existing.Send)
				log.Printf("[Hub] 使用者 %s 重複連線，關閉舊連線", client.UserID)
			}
			h.Clients[client.UserID] = client
			h.Mu.Unlock()
			log.Printf("[Hub] 使用者 %s 已連線", client.UserID)

		case client := <-h.Unregister:
			h.Mu.Lock()
			if _, ok := h.Clients[client.UserID]; ok {
				delete(h.Clients, client.UserID)
				close(client.Send)
				log.Printf("[Hub] 使用者 %s 已斷線", client.UserID)
			}
			h.Mu.Unlock()

		case message := <-h.Broadcast:
			h.Mu.RLock()
			for id, client := range h.Clients {
				select {
				case client.Send <- message:
				default:
					log.Printf("[Hub] 使用者 %s 發送緩衝已滿，強制斷線", id)
					go func(c *Client) {
						h.Mu.Lock()
						delete(h.Clients, c.UserID)
						close(c.Send)
						h.Mu.Unlock()
					}(client)
				}
			}
			h.Mu.RUnlock()
		}
	}
}

// SendToPlayer 向特定使用者發送訊息（執行緒安全）
func (h *Hub) SendToPlayer(userID string, msg interface{}) {
	h.Mu.RLock()
	defer h.Mu.RUnlock()

	if client, ok := h.Clients[userID]; ok {
		b, err := json.Marshal(msg)
		if err != nil {
			log.Printf("[Hub] 序列化訊息失敗: %v", err)
			return
		}
		select {
		case client.Send <- b:
		default:
			log.Printf("[Hub] 向使用者 %s 發送訊息失敗：緩衝已滿", userID)
		}
	}
}

// SendToGroup 向多個使用者發送訊息（執行緒安全）
func (h *Hub) SendToGroup(userIDs []string, msg interface{}) {
	b, err := json.Marshal(msg)
	if err != nil {
		log.Printf("[Hub] 序列化訊息失敗: %v", err)
		return
	}

	h.Mu.RLock()
	defer h.Mu.RUnlock()

	for _, id := range userIDs {
		if client, ok := h.Clients[id]; ok {
			select {
			case client.Send <- b:
			default:
				log.Printf("[Hub] 向使用者 %s 發送訊息失敗：緩衝已滿", id)
			}
		}
	}
}

// GetClientSafe 執行緒安全地取得單一用戶端
func (h *Hub) GetClientSafe(userID string) (*Client, bool) {
	h.Mu.RLock()
	defer h.Mu.RUnlock()
	c, ok := h.Clients[userID]
	return c, ok
}

// GetClientsSafe 執行緒安全地取得多個用戶端的快照
func (h *Hub) GetClientsSafe(userIDs []string) map[string]*Client {
	h.Mu.RLock()
	defer h.Mu.RUnlock()

	result := make(map[string]*Client, len(userIDs))
	for _, id := range userIDs {
		if c, ok := h.Clients[id]; ok {
			result[id] = c
		}
	}
	return result
}

// ConnectionCount 回傳目前線上連線數（執行緒安全）
func (h *Hub) ConnectionCount() int {
	h.Mu.RLock()
	defer h.Mu.RUnlock()
	return len(h.Clients)
}
