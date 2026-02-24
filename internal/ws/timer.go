package ws

import (
	"log"
	"time"
)

// TurnDuration 每個回合的時間限制（秒）
const TurnDuration = 15

// TurnTimer 管理特定對局的回合計時器
type TurnTimer struct {
	MatchID     string
	PlayerID    string
	TimeoutChan chan struct{}
}

// StartAutoPlayTimer 啟動玩家的回合倒數計時
func StartAutoPlayTimer(hub *Hub, matchID string, playerID string, currentTurnIndex int) {
	go func() {
		select {
		case <-time.After(time.Duration(TurnDuration) * time.Second):
			log.Printf("[自動出牌] 對局 %s - 玩家 %s 超時！執行自動出牌", matchID, playerID)
			ExecuteAutoDiscard(hub, matchID, playerID)
		}
	}()
}

// ExecuteAutoDiscard 模擬玩家自動摸牌並打出最後一張牌
func ExecuteAutoDiscard(hub *Hub, matchID, playerID string) {
	fakePayload := map[string]interface{}{
		"action":      "discard",
		"auto_played": true,
	}

	broadcastMsg := OutboundMessage{
		Type:    "state_sync",
		Payload: fakePayload,
	}
	hub.SendToPlayer(playerID, broadcastMsg)
}
