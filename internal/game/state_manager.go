package game

import (
	"sync"
	"time"
)

// MatchManager 管理所有進行中的對局（記憶體內）
// 大規模部署時應改為透過 Redis 同步
type MatchManager struct {
	mu      sync.RWMutex
	Matches map[string]*MatchSession
}

// MatchSession 單一對局的完整會話資料
type MatchSession struct {
	Mu           sync.RWMutex
	State        *MahjongState
	Deck         []Tile
	Status       string  // "waiting", "playing", "finished", "terminated"
	GameMode     string  // "hk", "sichuan", "tw"
	BaseBet      float64
	LastActivity time.Time
}

// GlobalMatchManager 全域對局管理器
var GlobalMatchManager *MatchManager

func init() {
	GlobalMatchManager = &MatchManager{
		Matches: make(map[string]*MatchSession),
	}
}

// CreateMatch 初始化新的對局並儲存
func (m *MatchManager) CreateMatch(matchID string, players []string, gameMode string, baseBet float64) *MatchSession {
	m.mu.Lock()
	defer m.mu.Unlock()

	deck := Shuffle(GenerateDeck())
	hands, remainingDeck := DealTiles(deck, players)

	state := &MahjongState{
		MatchID:     matchID,
		Players:     players,
		CurrentTurn: players[0],
		DeckSize:    len(remainingDeck),
		Hands:       hands,
		Revealed:    make(map[string][][]Tile),
		Discards:    make([]Tile, 0),
	}

	session := &MatchSession{
		State:        state,
		Deck:         remainingDeck,
		Status:       "playing",
		GameMode:     gameMode,
		BaseBet:      baseBet,
		LastActivity: time.Now(),
	}

	m.Matches[matchID] = session

	go session.RunTurnTimer()

	return session
}

// GetMatch 執行緒安全地取得對局
func (m *MatchManager) GetMatch(matchID string) (*MatchSession, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	session, exists := m.Matches[matchID]
	return session, exists
}

// RemoveMatch 對局結束後從記憶體移除
func (m *MatchManager) RemoveMatch(matchID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if session, exists := m.Matches[matchID]; exists {
		session.Mu.Lock()
		session.Status = "terminated"
		session.Mu.Unlock()
	}
	delete(m.Matches, matchID)
}

// GetMatchCount 回傳活躍對局數（供管理儀表板使用）
func (m *MatchManager) GetMatchCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.Matches)
}

// DrawTile 從牌山摸牌的包裝方法，處理實體牌山
func (ms *MatchSession) DrawTile() (*Tile, bool) {
	ms.Mu.Lock()
	defer ms.Mu.Unlock()

	if len(ms.Deck) == 0 {
		return nil, false
	}

	drawn := ms.Deck[0]
	ms.Deck = ms.Deck[1:]

	ms.State.Hands[ms.State.CurrentTurn] = append(ms.State.Hands[ms.State.CurrentTurn], drawn)
	ms.State.DeckSize = len(ms.Deck)
	ms.State.LastAction = "draw"
	ms.State.LastTile = &drawn

	ms.LastActivity = time.Now()

	return &drawn, true
}

// Discard 出牌的包裝方法
func (ms *MatchSession) Discard(playerID string, tileID int) bool {
	ms.Mu.Lock()
	defer ms.Mu.Unlock()

	success := ms.State.Discard(playerID, tileID)
	if success {
		ms.LastActivity = time.Now()
	}
	return success
}

// StateForPlayer 產生針對特定玩家的遮罩狀態（隱藏對手手牌）
func (ms *MatchSession) StateForPlayer(playerID string) map[string]interface{} {
	ms.Mu.RLock()
	defer ms.Mu.RUnlock()

	maskedHands := make(map[string][]Tile)
	for pID, hand := range ms.State.Hands {
		if pID == playerID {
			maskedHands[pID] = hand
		} else {
			dummyHand := make([]Tile, len(hand))
			for i := range dummyHand {
				dummyHand[i] = Tile{ID: -1, Type: TileType("hidden"), Value: 0}
			}
			maskedHands[pID] = dummyHand
		}
	}

	return map[string]interface{}{
		"match_id":     ms.State.MatchID,
		"players":      ms.State.Players,
		"current_turn": ms.State.CurrentTurn,
		"deck_size":    ms.State.DeckSize,
		"discards":     ms.State.Discards,
		"hands":        maskedHands,
		"revealed":     ms.State.Revealed,
		"last_action":  ms.State.LastAction,
		"last_tile":    ms.State.LastTile,
	}
}

// RunTurnTimer 回合計時器背景 Goroutine
// 若玩家未在時限內操作，視為斷線或惡意掛機，整局解散，並依照斷線處理機制扣除預扣押金（後續於 PostgreSQL 結算處理）
func (ms *MatchSession) RunTurnTimer() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		<-ticker.C

		ms.Mu.RLock()
		status := ms.Status
		lastActivity := ms.LastActivity
		currentTurn := ms.State.CurrentTurn
		
		actionTimeout := 60 * time.Second // 嚴格 60 秒斷線保護
		ms.Mu.RUnlock()

		if status != "playing" {
			return
		}

		if time.Since(lastActivity) > actionTimeout {
			ms.Mu.Lock()
			ms.Status = "terminated"
			// 觸發前端結算或斷線動畫，這裡由 WebSocket Hub 定時清理 MatchSession 或發出 terminated 廣播
			// 將 AITakeover 用作簡單的斷線標記
			ms.State.AITakeover[currentTurn] = true
			ms.Mu.Unlock()
			return
		}
	}
}
