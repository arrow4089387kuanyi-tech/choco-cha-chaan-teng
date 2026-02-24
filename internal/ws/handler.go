package ws

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"
	"mahjong/internal/game"
	"mahjong/internal/game/mahjong"
	"mahjong/internal/models"
	gredis "mahjong/internal/redis"
	"mahjong/internal/repository"
	"mahjong/pkg/cache"
	"mahjong/pkg/db"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// HandleClientMessage 路由用戶端送入的訊息至對應的處理函式
func HandleClientMessage(client *Client, msg InboundMessage) {
	switch msg.Type {
	case "join_match":
		handleJoinMatch(client, msg.Payload)
	case "create_private_room":
		handleCreatePrivateRoom(client)
	case "join_private_match":
		handleJoinPrivateMatch(client, msg.Payload)
	case "game_action":
		handleGameAction(client, msg.Payload)
	default:
		log.Printf("[Handler] 收到未知的訊息類型: %s (使用者: %s)", msg.Type, client.UserID)
	}
}

// handleJoinMatch 處理加入配對排隊的請求
func handleJoinMatch(client *Client, payload json.RawMessage) {
	type JoinPayload struct {
		GameMode  string `json:"game_mode"`
		RoomLevel int    `json:"room_level"`
	}
	var joinInfo JoinPayload
	if err := json.Unmarshal(payload, &joinInfo); err != nil {
		client.Send <- []byte(`{"type":"error","payload":"無效的加入請求格式"}`)
		return
	}
	if joinInfo.GameMode == "" {
		joinInfo.GameMode = "hk"
	}

	if joinInfo.RoomLevel < 0 || joinInfo.RoomLevel > 4 {
		client.Send <- []byte(`{"type":"error","payload":"無效的房間等級"}`)
		return
	}

	levels, ok := game.GameConfig[joinInfo.GameMode]
	if !ok || len(levels) <= joinInfo.RoomLevel {
		client.Send <- []byte(`{"type":"error","payload":"無效的遊戲模式設定"}`)
		return
	}
	roomConfig := levels[joinInfo.RoomLevel]

	postgresDB := db.GetDB()
	var user models.User
	if err := postgresDB.Where("username = ?", client.UserID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			user = models.User{Username: client.UserID, ChipBalance: 0}
			postgresDB.Create(&user)
		} else {
			log.Printf("[Handler] 查詢使用者 %s 時發生資料庫錯誤: %v", client.UserID, err)
			client.Send <- []byte(`{"type":"error","payload":"伺服器內部錯誤"}`)
			return
		}
	}

	if user.ChipBalance < roomConfig.MinBalance {
		client.Send <- []byte(`{"type":"error","payload":"餘額不足，無法進入此房間"}`)
		return
	}

	redisClient := cache.GetRedis()
	queueTheme := fmt.Sprintf("%s.%d", joinInfo.GameMode, joinInfo.RoomLevel)
	// 將 client.UserID 加入佇列，確保與後續取用一致
	if err := gredis.JoinQueue([]string{client.UserID}, queueTheme); err != nil {
		log.Printf("[Handler] 加入配對排隊失敗: %v", err)
		client.Send <- []byte(`{"type":"error","payload":"配對系統暫時不可用"}`)
		return
	}

	queueKey := gredis.GetQueueKey(queueTheme)
	queueLen, _ := redisClient.LLen(cache.Ctx, queueKey).Result()
	client.Hub.Broadcast <- []byte(fmt.Sprintf(
		`{"type":"queue_update","payload":{"waiting":%d,"game_mode":"%s","room_level":%d}}`,
		queueLen, joinInfo.GameMode, joinInfo.RoomLevel,
	))

	players, err := gredis.CheckAndPopMatchQueue(redisClient, queueTheme)
	if err == nil && len(players) == 4 {
		startMatchWithPlayers(client.Hub, players, joinInfo.GameMode, joinInfo.RoomLevel, roomConfig)
	} else {
		// 佇列人數不足 4 人，5 秒後自動補 AI 機器人
		go func(hub *Hub, gm string, rl int, rc game.RoomLevel, qt string) {
			time.Sleep(5 * time.Second)

			// 重新檢查佇列長度
			redisC := cache.GetRedis()
			qKey := gredis.GetQueueKey(qt)
			qLen, _ := redisC.LLen(cache.Ctx, qKey).Result()

			if qLen > 0 && qLen < 4 {
				needed := 4 - int(qLen)
				log.Printf("[AI] 佇列 %s 人數不足 (%d/4)，補充 %d 個 AI 機器人", qt, qLen, needed)

				for i := 0; i < needed; i++ {
					botID := fmt.Sprintf("bot_%s_%d_%d", gm, rl, time.Now().UnixNano()%10000+int64(i))

					// 確保 AI 機器人的 DB 使用者存在
					postgresDB := db.GetDB()
					var botUser models.User
					if err := postgresDB.Where("username = ?", botID).First(&botUser).Error; err != nil {
						botUser = models.User{Username: botID, ChipBalance: 10000}
						postgresDB.Create(&botUser)
					}

					// 建立 AI Client 並註冊到 Hub
					botClient := &Client{
						Hub:    hub,
						Conn:   nil,
						Send:   make(chan []byte, 256),
						UserID: botID,
					}
					hub.Mu.Lock()
					hub.Clients[botID] = botClient
					hub.Mu.Unlock()

					// 加入 Redis 佇列
					gredis.JoinQueue([]string{botID}, qt)

					// 啟動 AI 迴圈
					go runAILoop(botClient)
				}

				// 重新嘗試配對
				players, err := gredis.CheckAndPopMatchQueue(redisC, qt)
				if err == nil && len(players) == 4 {
					startMatchWithPlayers(hub, players, gm, rl, rc)
				}
			}
		}(client.Hub, joinInfo.GameMode, joinInfo.RoomLevel, roomConfig, queueTheme)
	}
}

// startMatchWithPlayers 開始一局新對局
func startMatchWithPlayers(hub *Hub, players []string, gameMode string, roomLevel int, roomConfig game.RoomLevel) {
	matchID := uuid.New().String()

	postgresDB := db.GetDB()
	var usersInfo []models.User
	postgresDB.Where("username IN ?", players).Find(&usersInfo)
	pBals := make(map[string]float64)
	for _, u := range usersInfo {
		pBals[u.Username] = u.ChipBalance
	}
	for _, p := range players {
		if _, ok := pBals[p]; !ok {
			pBals[p] = roomConfig.BaseScore
		}
	}

	redisClient := cache.GetRedis()
	gredis.InitMatch(redisClient, matchID, pBals)

	snapshot := hub.GetClientsSafe(players)
	for _, p := range players {
		if c, ok := snapshot[p]; ok {
			c.MatchID = matchID
			c.GameMode = gameMode
		}
	}

	game.GlobalMatchManager.CreateMatch(matchID, players, gameMode, roomConfig.BaseScore)
	session, _ := game.GlobalMatchManager.GetMatch(matchID)

	for _, p := range players {
		if c, ok := snapshot[p]; ok {
			maskedState := session.StateForPlayer(p)
			startMsg := OutboundMessage{
				Type: "match_start",
				Payload: map[string]interface{}{
					"match_id": matchID,
					"state":    maskedState,
				},
			}
			b, _ := json.Marshal(startMsg)
			select {
			case c.Send <- b:
			default:
				log.Printf("[Handler] 向使用者 %s 發送配對開始訊息失敗", p)
			}
		}
	}
}

// handleCreatePrivateRoom 處理創建私房請求
func handleCreatePrivateRoom(client *Client) {
	roomID := game.GlobalRoomManager.CreateRoom(client.UserID)
	botLink := fmt.Sprintf("https://t.me/your_bot?start=%s", roomID)
	
	msg := OutboundMessage{
		Type: "private_room_created",
		Payload: map[string]interface{}{
			"room_id":     roomID,
			"invite_link": botLink,
		},
	}
	b, _ := json.Marshal(msg)
	client.Send <- b
}

// handleJoinPrivateMatch 處理加入私房請求
func handleJoinPrivateMatch(client *Client, payload json.RawMessage) {
	type JoinPrivatePayload struct {
		RoomID    string  `json:"room_id"`
		GameMode  string  `json:"game_mode"`
		BaseScore float64 `json:"base_score"`
	}
	var req JoinPrivatePayload
	if err := json.Unmarshal(payload, &req); err != nil {
		client.Send <- []byte(`{"type":"error","payload":"無效的加入格式"}`)
		return
	}

	if req.GameMode == "" {
		req.GameMode = "hk" // 預設旺角冰室
	}
	if req.BaseScore <= 0 {
		req.BaseScore = 1.0
	}

	players, err := game.GlobalRoomManager.JoinRoom(req.RoomID, client.UserID)
	if err != nil {
		client.Send <- []byte(fmt.Sprintf(`{"type":"error","payload":"%s"}`, err.Error()))
		return
	}

	// 廣播給房間內所有人最新人數
	roomSnapshot := client.Hub.GetClientsSafe(players)
	updateMsg := OutboundMessage{
		Type: "private_room_update",
		Payload: map[string]interface{}{
			"room_id": req.RoomID,
			"players": players,
			"waiting": 4 - len(players),
		},
	}
	updateBytes, _ := json.Marshal(updateMsg)
	for _, p := range players {
		if c, ok := roomSnapshot[p]; ok {
			c.Send <- updateBytes
		}
	}

	// 滿 4 人啟動私房對局
	if len(players) == 4 {
		matchID := uuid.New().String()
		redisClient := cache.GetRedis()

		var usersInfo []models.User
		db.GetDB().Where("username IN ?", players).Find(&usersInfo)
		pBals := make(map[string]float64)
		for _, u := range usersInfo {
			pBals[u.Username] = u.ChipBalance
		}
		for _, p := range players {
			if _, ok := pBals[p]; !ok {
				pBals[p] = req.BaseScore // 安全性備用
			}
		}

		gredis.InitMatch(redisClient, matchID, pBals)

		for _, p := range players {
			if c, ok := roomSnapshot[p]; ok {
				c.MatchID = matchID
				c.GameMode = req.GameMode
			}
		}

		game.GlobalMatchManager.CreateMatch(matchID, players, req.GameMode, req.BaseScore)
		session, _ := game.GlobalMatchManager.GetMatch(matchID)

		for _, p := range players {
			if c, ok := roomSnapshot[p]; ok {
				maskedState := session.StateForPlayer(p)
				startMsg := OutboundMessage{
					Type: "match_start",
					Payload: map[string]interface{}{
						"match_id": matchID,
						"state":    maskedState,
					},
				}
				b, _ := json.Marshal(startMsg)
				select {
				case c.Send <- b:
				default:
					log.Printf("[Handler] 向使用者 %s 發送私房開始訊息失敗", p)
				}
			}
		}
	}
}

// handleGameAction 處理遊戲中的動作（打牌、摸牌、碰、胡等）
func handleGameAction(client *Client, payload json.RawMessage) {
	if client.MatchID == "" {
		return
	}

	type GameActionPayload struct {
		Action   string  `json:"action"`
		TileID   int     `json:"tile_id"`
		TargetID string  `json:"target_id"`
		Amount   float64 `json:"amount"`
	}

	var action GameActionPayload
	if err := json.Unmarshal(payload, &action); err != nil {
		client.Send <- []byte(`{"type":"error","payload":"無效的動作格式"}`)
		return
	}

	session, exists := game.GlobalMatchManager.GetMatch(client.MatchID)
	if !exists {
		client.Send <- []byte(`{"type":"error","payload":"對局不存在"}`)
		return
	}

	// 玩家送出任何動作時，代表已回歸連線，解除 AI 接管
	session.Mu.Lock()
	if session.State.AITakeover[client.UserID] {
		session.State.AITakeover[client.UserID] = false
		client.DisconnectedAt = nil
		log.Printf("[WS] 玩家 %s 已恢復連線，解除 AI 接管", client.UserID)
	}
	session.Mu.Unlock()

	switch action.Action {
	case "draw":
		if session.State.CurrentTurn != client.UserID {
			client.Send <- []byte(`{"type":"error","payload":"還沒輪到你"}`)
			return
		}

		tile, success := session.DrawTile()
		if !success {
			client.Hub.Broadcast <- []byte(`{"type":"game_terminated","payload":{"reason":"流局"}}`)
			return
		}

		drawMsg := OutboundMessage{
			Type: "draw_tile",
			Payload: map[string]interface{}{
				"player_id": client.UserID,
				"tile":      tile,
			},
		}
		b, _ := json.Marshal(drawMsg)
		client.Send <- b

		broadcastStateSync(client.Hub, session)

	case "discard":
		if session.State.CurrentTurn != client.UserID {
			return
		}
		success := session.Discard(client.UserID, action.TileID)
		if !success {
			client.Send <- []byte(`{"type":"error","payload":"無效的出牌"}`)
			return
		}

		broadcastStateSync(client.Hub, session)

		claimMsg := OutboundMessage{
			Type: "request_claim",
			Payload: map[string]interface{}{
				"target_id": client.UserID,
				"tile":      session.State.LastTile,
			},
		}
		claimB, _ := json.Marshal(claimMsg)
		client.Hub.Broadcast <- claimB

	case "claim":
		session.Mu.Lock()
		session.State.CurrentTurn = client.UserID
		session.Mu.Unlock()
		broadcastStateSync(client.Hub, session)

	case "skip":
		session.Mu.Lock()
		session.State.NextTurn()
		session.Mu.Unlock()
		broadcastStateSync(client.Hub, session)

	case "win":
		redisClient := cache.GetRedis()
		postgresDB := db.GetDB()
		var user models.User
		referrerIDStr := ""
		if err := postgresDB.Where("username = ?", client.UserID).First(&user).Error; err == nil {
			if user.ReferrerID != nil {
				referrerIDStr = fmt.Sprintf("%d", *user.ReferrerID)
			}
		}
		handleWinAction(client, redisClient, referrerIDStr)

	default:
		client.Send <- []byte(`{"type":"error","payload":"未知的遊戲動作"}`)
	}
}

// broadcastStateSync 向該局所有 4 位玩家發送各自的遮罩狀態
func broadcastStateSync(hub *Hub, session *game.MatchSession) {
	session.Mu.RLock()
	playersCopy := make([]string, len(session.State.Players))
	copy(playersCopy, session.State.Players)
	session.Mu.RUnlock()

	snapshot := hub.GetClientsSafe(playersCopy)
	for _, p := range playersCopy {
		if c, ok := snapshot[p]; ok {
			syncMsg := OutboundMessage{
				Type:    "state_sync",
				Payload: session.StateForPlayer(p),
			}
			b, _ := json.Marshal(syncMsg)
			select {
			case c.Send <- b:
			default:
				log.Printf("[Handler] 向使用者 %s 發送狀態同步失敗", p)
			}
		}
	}
}

// handleWinAction 處理胡牌動作，包含番數計算、抽水、推薦人佣金
func handleWinAction(client *Client, redisClient *redis.Client, referrerIDStr string) {
	session, exists := game.GlobalMatchManager.GetMatch(client.MatchID)
	if !exists {
		log.Printf("[Handler] 胡牌動作失敗：找不到對局 %s", client.MatchID)
		return
	}

	session.Mu.RLock()
	losers := make([]string, 0, 3)
	for _, p := range session.State.Players {
		if p != client.UserID {
			losers = append(losers, p)
		}
	}

	winningHand := make([]game.Tile, len(session.State.Hands[client.UserID]))
	copy(winningHand, session.State.Hands[client.UserID])

	if session.State.CurrentTurn != client.UserID && session.State.LastTile != nil {
		winningHand = append(winningHand, *session.State.LastTile)
	}

	var revealed [][]game.Tile
	if r, ok := session.State.Revealed[client.UserID]; ok {
		revealed = r
	}
	session.Mu.RUnlock()

	fan := game.CalculateFan(winningHand, revealed)
	if fan == 0 {
		client.Send <- []byte(`{"type":"error","payload":"無效的胡牌牌組"}`)
		return
	}

	baseBet := session.BaseBet

	var rule mahjong.MahjongRule
	switch client.GameMode {
	case "sichuan":
		rule = mahjong.NewSichuanRule(baseBet)
	case "tw":
		rule = mahjong.NewTWRule(baseBet, 5.0)
	default:
		rule = mahjong.NewHKRule(baseBet)
	}

	mjAction := mahjong.Action{
		Type:     "win",
		PlayerID: client.UserID,
	}
	_, feeRate := rule.CalculatePayout(mjAction, game.MahjongState{})

	res, err := gredis.ProcessWinAction(redisClient, client.MatchID, client.UserID, losers, fan, baseBet, referrerIDStr, feeRate)
	if err != nil {
		log.Printf("[Handler] 胡牌結算錯誤: %v", err)
		return
	}

	if !res.Success {
		client.Hub.Broadcast <- []byte(fmt.Sprintf(
			`{"type":"BANKRUPTCY_LOGOUT","payload":{"reason":"%s 破產，遊戲結束"}}`,
			res.BankruptUser,
		))

		// 踢回大廳機制：強迫該局所有玩家解除 MatchID
		playersSnapshot := client.Hub.GetClientsSafe(session.State.Players)
		for _, p := range session.State.Players {
			if c, ok := playersSnapshot[p]; ok {
				c.MatchID = ""
			}
		}

		go settleMatchProcess(client.MatchID)
		return
	}

	b, _ := json.Marshal(OutboundMessage{
		Type: "game_terminated",
		Payload: map[string]interface{}{
			"reason":         "胡牌結算",
			"winner":         client.UserID,
			"fan":            fan,
			"final_balances": res.NewBalances,
		},
	})
	client.Hub.Broadcast <- b

	go settleMatchProcess(client.MatchID)
}

// settleMatchProcess 非同步將 Redis 中的臨時結算寫入 PostgreSQL 持久化
func settleMatchProcess(matchID string) {
	redisClient := cache.GetRedis()
	postgresDB := db.GetDB()

	stateKey := "mahjong:match:" + matchID + ":balances"
	bals, err := redisClient.HGetAll(cache.Ctx, stateKey).Result()
	if err != nil {
		log.Printf("[結算] 無法從 Redis 取得對局 %s 的餘額: %v", matchID, err)
		return
	}

	finalBalances := make(map[string]float64)
	for userStr, balStr := range bals {
		var f float64
		fmt.Sscanf(balStr, "%f", &f)
		finalBalances[userStr] = f
	}

	err = repository.ProcessSettlement(postgresDB, matchID, finalBalances, 0, nil)
	if err != nil {
		log.Printf("[嚴重] 對局 %s 結算寫入 PostgreSQL 失敗: %v", matchID, err)
	}

	game.GlobalMatchManager.RemoveMatch(matchID)
}
