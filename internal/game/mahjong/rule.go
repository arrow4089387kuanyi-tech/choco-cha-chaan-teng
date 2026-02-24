package mahjong

import "mahjong/internal/game"

// Action 代表玩家的標準化操作決策
type Action struct {
	Type     string `json:"type"`      // "discard", "draw", "pong", "kong", "chow", "win"
	TileID   int    `json:"tile_id"`   // 操作的牌 ID
	PlayerID string `json:"player_id"` // 執行操作的玩家
	TargetID string `json:"target_id"` // 操作的目標玩家
}

// MahjongRule 麻將規則變體的策略模式介面
type MahjongRule interface {
	// InitDeck 產生對應規則的牌組（香港 136 張、四川 108 張、台灣 144 張）
	InitDeck() []game.Tile

	// DealCards 發牌，回傳各玩家手牌及剩餘牌山
	DealCards(deck []game.Tile, players []string) (map[string][]game.Tile, []game.Tile)

	// ValidateAction 驗證玩家的操作是否符合該規則變體
	ValidateAction(action Action, state game.MahjongState) bool

	// CalculatePayout 計算特定操作的籌碼轉移金額及平台抽水比率
	CalculatePayout(action Action, state game.MahjongState) (map[string]float64, float64)

	// IsGameOver 檢查是否滿足終局條件
	IsGameOver(state game.MahjongState) bool
}
