package mahjong

import (
	"math"

	"mahjong/internal/game"
)

// HKRule 實作香港麻將（13 張、旺角冰室）的規則策略
type HKRule struct {
	BaseBet float64
}

// NewHKRule 建立香港麻將規則
func NewHKRule(baseBet float64) *HKRule {
	return &HKRule{BaseBet: baseBet}
}

// InitDeck 產生香港麻將牌組（136 張，不含花牌）
func (r *HKRule) InitDeck() []game.Tile {
	return game.GenerateDeck()
}

// DealCards 標準發牌：每人 13 張，莊家 14 張
func (r *HKRule) DealCards(deck []game.Tile, players []string) (map[string][]game.Tile, []game.Tile) {
	return game.DealTiles(deck, players)
}

// ValidateAction 驗證操作是否符合香港規則
func (r *HKRule) ValidateAction(action Action, state game.MahjongState) bool {
	hand := state.Hands[action.PlayerID]

	switch action.Type {
	case "discard":
		// 只有輪到你才能打牌
		if state.CurrentTurn != action.PlayerID {
			return false
		}
		// 確認打出的牌在手中
		for _, t := range hand {
			if t.ID == action.TileID {
				return true
			}
		}
		return false

	case "pong":
		// 需要手中有 2 張相同的牌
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

	case "chow":
		// 香港麻將：不能吃
		return false

	case "win":
		if state.InterruptTile != nil {
			// 榮和
			testHand := make([]game.Tile, len(hand))
			copy(testHand, hand)
			testHand = append(testHand, *state.InterruptTile)
			if !game.CheckWin(testHand) {
				return false
			}
			// 香港規則：最低 3 番
			fan := game.CalculateFan(testHand, state.Revealed[action.PlayerID])
			return fan >= 3
		}
		// 自摸
		if !game.CheckWin(hand) {
			return false
		}
		fan := game.CalculateFan(hand, state.Revealed[action.PlayerID])
		return fan >= 3

	case "self_kong":
		// 暗槓：手中 4 張相同
		counts := game.TileCounts(hand)
		for _, vals := range counts {
			for _, c := range vals {
				if c == 4 {
					return true
				}
			}
		}
		return false

	case "pass":
		return true
	}

	return false
}

// CalculatePayout 計算籌碼轉移及抽水比率
// 香港規則：番數制，每番 × 底注 × 2^(番-1)
// 自摸三家賠，放銃一人賠
func (r *HKRule) CalculatePayout(action Action, state game.MahjongState) (map[string]float64, float64) {
	payouts := make(map[string]float64)
	feeRate := 0.03

	if action.Type != "win" {
		return payouts, feeRate
	}

	hand := state.Hands[action.PlayerID]
	revealed := state.Revealed[action.PlayerID]
	isSelfDrawn := state.LastAction == "draw" || state.LastAction == "self_kong"
	isConcealed := len(revealed) == 0

	ctx := game.WinContext{
		IsSelfDrawn: isSelfDrawn,
		IsConcealed: isConcealed,
	}

	fan := game.CalculateFanWithContext(hand, revealed, ctx)

	// 香港番數制：底注 × 2^(番-1)，封頂 13 番
	if fan > 13 {
		fan = 13
	}
	winAmount := r.BaseBet * math.Pow(2, float64(fan-1))

	if isSelfDrawn {
		// 自摸：三家各賠
		for _, pid := range state.Players {
			if pid == action.PlayerID {
				continue
			}
			payouts[pid] = -winAmount
		}
		payouts[action.PlayerID] = winAmount * float64(len(state.Players)-1)
	} else {
		// 放銃：放銃者獨賠
		loserID := state.LastDiscarder
		payouts[loserID] = -winAmount
		payouts[action.PlayerID] = winAmount
	}

	return payouts, feeRate
}

// IsGameOver 香港規則的終局判斷：有人胡牌或牌山摸完即結束
func (r *HKRule) IsGameOver(state game.MahjongState) bool {
	if state.LastAction == "win" {
		return true
	}
	if state.DeckSize == 0 {
		return true
	}
	return false
}
