package ws

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"time"

	"mahjong/internal/game"
)

// SpawnAIBots 為指定的配對佇列產生 AI 機器人填滿至 4 人
// 當真人玩家加入佇列但人數不足時，延遲數秒後自動產生 AI 玩家
func SpawnAIBots(hub *Hub, gameMode string, roomLevel int, neededCount int) {
	for i := 0; i < neededCount; i++ {
		botID := fmt.Sprintf("bot_%s_%d_%d", gameMode, roomLevel, rand.Intn(9999))

		botClient := &Client{
			Hub:    hub,
			Conn:   nil, // AI 不需要真實 WebSocket
			Send:   make(chan []byte, 256),
			UserID: botID,
		}

		// 註冊進 Hub（讓 broadcastStateSync 找得到）
		hub.Mu.Lock()
		hub.Clients[botID] = botClient
		hub.Mu.Unlock()

		log.Printf("[AI] 機器人 %s 已加入排隊 (%s L%d)", botID, gameMode, roomLevel)

		// 啟動 AI 思考迴圈
		go runAILoop(botClient)
	}
}

// runAILoop 監聽 AI 收到的訊息並自動回應
func runAILoop(bot *Client) {
	defer func() {
		bot.Hub.Mu.Lock()
		delete(bot.Hub.Clients, bot.UserID)
		bot.Hub.Mu.Unlock()
		log.Printf("[AI] 機器人 %s 已離開", bot.UserID)
	}()

	for msg := range bot.Send {
		var outMsg OutboundMessage
		if err := json.Unmarshal(msg, &outMsg); err != nil {
			continue
		}

		switch outMsg.Type {
		case "match_start":
			log.Printf("[AI] 機器人 %s 已進入對局", bot.UserID)
			// 等一下再摸牌，給人類玩家看到配對動畫
			time.Sleep(1500 * time.Millisecond)
			aiTryAction(bot)

		case "state_sync":
			// 每次狀態同步後，如果輪到 AI，就自動行動
			time.Sleep(time.Duration(800+rand.Intn(1200)) * time.Millisecond)
			aiTryAction(bot)

		case "request_claim":
			// AI 不碰不吃，直接跳過
			time.Sleep(500 * time.Millisecond)
			aiSendAction(bot, "skip", 0)

		case "draw_tile":
			// AI 摸到牌後，隨機出一張
			time.Sleep(time.Duration(600+rand.Intn(1000)) * time.Millisecond)
			aiAutoDiscard(bot)

		case "game_terminated":
			log.Printf("[AI] 機器人 %s 對局結束", bot.UserID)
			return
		}
	}
}

// aiTryAction 檢查是否輪到 AI，若是則摸牌
func aiTryAction(bot *Client) {
	if bot.MatchID == "" {
		return
	}

	session, exists := game.GlobalMatchManager.GetMatch(bot.MatchID)
	if !exists {
		return
	}

	session.Mu.Lock()
	currentTurn := session.State.CurrentTurn
	lastAction := session.State.LastAction
	session.Mu.Unlock()

	if currentTurn != bot.UserID {
		return
	}

	if lastAction != "draw" {
		// 需要摸牌
		aiSendAction(bot, "draw", 0)
	} else {
		// 已摸過，需要出牌
		aiAutoDiscard(bot)
	}
}

// aiAutoDiscard 從手牌中隨機選一張出牌
func aiAutoDiscard(bot *Client) {
	if bot.MatchID == "" {
		return
	}

	session, exists := game.GlobalMatchManager.GetMatch(bot.MatchID)
	if !exists {
		return
	}

	session.Mu.Lock()
	hand := session.State.Hands[bot.UserID]
	currentTurn := session.State.CurrentTurn
	session.Mu.Unlock()

	if currentTurn != bot.UserID || len(hand) == 0 {
		return
	}

	// 隨機選牌
	idx := rand.Intn(len(hand))
	tileID := hand[idx].ID

	aiSendAction(bot, "discard", tileID)
}

// aiSendAction 模擬 AI 發送遊戲動作
func aiSendAction(bot *Client, action string, tileID int) {
	payload, _ := json.Marshal(map[string]interface{}{
		"action":  action,
		"tile_id": tileID,
	})

	inMsg := InboundMessage{
		Type:    "game_action",
		Payload: payload,
	}

	HandleClientMessage(bot, inMsg)
}
