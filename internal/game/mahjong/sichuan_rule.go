package mahjong

import (
	"math"

	"mahjong/internal/game"
)

// SichuanRule 實作四川血戰到底麻將（108 張）的規則策略
type SichuanRule struct {
	BaseBet float64
}

// NewSichuanRule 建立四川麻將規則
func NewSichuanRule(baseBet float64) *SichuanRule {
	return &SichuanRule{BaseBet: baseBet}
}

// InitDeck 產生四川麻將牌組（108 張，僅萬、筒、條，無字牌）
func (r *SichuanRule) InitDeck() []game.Tile {
	fullDeck := game.GenerateDeck()
	sichuanDeck := make([]game.Tile, 0, 108)

	for _, tile := range fullDeck {
		if tile.Type == game.Wind || tile.Type == game.Dragon {
			continue
		}
		sichuanDeck = append(sichuanDeck, tile)
	}

	return sichuanDeck
}

// DealCards 標準發牌：每人 13 張
func (r *SichuanRule) DealCards(deck []game.Tile, players []string) (map[string][]game.Tile, []game.Tile) {
	return game.DealTiles(deck, players)
}

// ValidateAction 四川規則驗證：不允許吃牌，必須定缺
func (r *SichuanRule) ValidateAction(action Action, state game.MahjongState) bool {
	hand := state.Hands[action.PlayerID]

	switch action.Type {
	case "void_suit":
		// 定缺宣佈（只在定缺階段允許）
		return state.Phase == game.PhaseVoidSuit

	case "chow":
		return false // 四川不能吃

	case "discard":
		// 定缺階段不能打牌
		if state.Phase == game.PhaseVoidSuit {
			return false
		}
		if state.CurrentTurn != action.PlayerID {
			return false
		}
		for _, t := range hand {
			if t.ID == action.TileID {
				return true
			}
		}
		return false

	case "pong":
		if state.InterruptTile == nil {
			return false
		}
		count := 0
		for _, t := range hand {
			if t.Type == state.InterruptTile.Type && t.Value == state.InterruptTile.Value {
				count++
			}
		}
		return count >= 2

	case "kong":
		if state.InterruptTile == nil {
			return false
		}
		count := 0
		for _, t := range hand {
			if t.Type == state.InterruptTile.Type && t.Value == state.InterruptTile.Value {
				count++
			}
		}
		return count >= 3

	case "win":
		// 四川：手中有缺門花色的牌不能胡
		if !state.CanWinWithVoidedSuit(action.PlayerID) {
			return false
		}
		if state.InterruptTile != nil {
			testHand := make([]game.Tile, len(hand))
			copy(testHand, hand)
			testHand = append(testHand, *state.InterruptTile)
			return game.CheckWin(testHand)
		}
		return game.CheckWin(hand)

	case "pass":
		return true
	}

	return false
}

// CalculatePayout 計算籌碼轉移及抽水比率
// 四川規則：底注 × 2^番 × 根數加倍
func (r *SichuanRule) CalculatePayout(action Action, state game.MahjongState) (map[string]float64, float64) {
	payouts := make(map[string]float64)
	feeRate := 0.05

	if action.Type != "win" {
		return payouts, feeRate
	}

	hand := state.Hands[action.PlayerID]
	revealed := state.Revealed[action.PlayerID]
	isSelfDrawn := state.LastAction == "draw"

	ctx := game.WinContext{
		IsSelfDrawn: isSelfDrawn,
		IsConcealed: len(revealed) == 0,
	}

	fan := game.CalculateFanWithContext(hand, revealed, ctx)
	winAmount := r.BaseBet * math.Pow(2, float64(fan))

	if isSelfDrawn {
		for _, pid := range state.Players {
			if pid == action.PlayerID {
				continue
			}
			payouts[pid] = -winAmount
		}
		payouts[action.PlayerID] = winAmount * float64(len(state.Players)-1)
	} else {
		loserID := state.LastDiscarder
		payouts[loserID] = -winAmount
		payouts[action.PlayerID] = winAmount
	}

	return payouts, feeRate
}

// IsGameOver 四川血戰規則的終局判斷：牌山摸完
// 注意：血戰到底模式中一家胡了繼續打到三家胡或牌山摸完
func (r *SichuanRule) IsGameOver(state game.MahjongState) bool {
	if state.DeckSize == 0 {
		return true
	}
	return false
}
