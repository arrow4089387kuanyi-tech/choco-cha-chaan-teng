package mahjong

import "mahjong/internal/game"

// TWRule 實作台灣 16 張麻將的規則策略
type TWRule struct {
	BaseBet float64 // 「底」
	TaiBet  float64 // 「台」的倍率
}

// NewTWRule 建立台灣麻將規則
func NewTWRule(baseBet, taiBet float64) *TWRule {
	return &TWRule{
		BaseBet: baseBet,
		TaiBet:  taiBet,
	}
}

// InitDeck 產生台灣麻將牌組（144 張，含花牌）
func (r *TWRule) InitDeck() []game.Tile {
	baseDeck := game.GenerateDeck() // 136 張
	id := len(baseDeck) + 1

	// 加入 8 張花牌：春(1)夏(2)秋(3)冬(4)/梅(5)蘭(6)竹(7)菊(8)
	for i := 1; i <= 8; i++ {
		baseDeck = append(baseDeck, game.Tile{
			ID:    id,
			Type:  game.Flower,
			Value: i,
			Name:  "flower",
		})
		id++
	}

	return baseDeck
}

// DealCards 台灣麻將發牌：每人 16 張
func (r *TWRule) DealCards(deck []game.Tile, players []string) (map[string][]game.Tile, []game.Tile) {
	hands := make(map[string][]game.Tile)

	for _, player := range players {
		hands[player] = make([]game.Tile, 0, 16)
		for i := 0; i < 16; i++ {
			if len(deck) == 0 {
				break
			}
			tile := deck[0]
			deck = deck[1:]
			hands[player] = append(hands[player], tile)
		}
	}

	return hands, deck
}

// ValidateAction 台灣規則驗證：可以吃碰槓
func (r *TWRule) ValidateAction(action Action, state game.MahjongState) bool {
	hand := state.Hands[action.PlayerID]

	switch action.Type {
	case "discard":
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

	case "chow":
		// 台灣可以吃牌（僅下家）
		if state.InterruptTile == nil {
			return false
		}
		return game.CanChowWith(hand, *state.InterruptTile)

	case "win":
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

// CalculatePayout 台灣規則：底 + 台 × 台數
func (r *TWRule) CalculatePayout(action Action, state game.MahjongState) (map[string]float64, float64) {
	payouts := make(map[string]float64)
	feeRate := 0.08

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

	tai := game.CalculateFanWithContext(hand, revealed, ctx)

	// 花牌加台：每朵花 = +1 台
	tai += state.CountFlowers(action.PlayerID)

	winAmount := r.BaseBet + r.TaiBet*float64(tai)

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

// IsGameOver 台灣規則的終局判斷：有人胡牌或牌山剩 16 張流局
func (r *TWRule) IsGameOver(state game.MahjongState) bool {
	if state.LastAction == "win" {
		return true
	}
	if state.DeckSize <= 16 {
		return true
	}
	return false
}
