package game

import "sort"

// GamePhase 遊戲階段
type GamePhase string

const (
	PhaseVoidSuit GamePhase = "void_suit" // 四川：定缺階段
	PhasePlaying  GamePhase = "playing"   // 正常打牌
)

// MahjongState 麻將牌桌的即時狀態
type MahjongState struct {
	MatchID       string              `json:"match_id"`
	Players       []string            `json:"players"`
	CurrentTurn   string              `json:"current_turn"`
	DeckSize      int                 `json:"deck_size"`
	Discards      []Tile              `json:"discards"`
	Hands         map[string][]Tile   `json:"hands"`
	Revealed      map[string][][]Tile `json:"revealed"`
	LastAction    string              `json:"last_action"`
	LastTile      *Tile               `json:"last_tile"`
	LastDiscarder string              `json:"last_discarder"`     // 最後出牌者
	TurnExpiresAt int64               `json:"turn_expires_at"`
	AITakeover    map[string]bool     `json:"ai_takeover"`
	Phase         GamePhase           `json:"phase"`              // 遊戲階段

	// ── 碰/槓/胡中斷窗口 ──
	PendingActions map[string][]string `json:"pending_actions"` // playerID → ["pong","kong","win"]
	InterruptTile  *Tile               `json:"interrupt_tile"`  // 觸發中斷的那張牌

	// ── 四川定缺 ──
	VoidedSuits map[string]TileType `json:"voided_suits"` // playerID → 缺的花色

	// ── 台灣花牌 ──
	Flowers map[string][]Tile `json:"flowers"` // playerID → 收到的花牌
}

// InitGameState 建立新的遊戲狀態記錄
func InitGameState(matchID string, players []string) *MahjongState {
	deck := Shuffle(GenerateDeck())
	hands, remainingDeck := DealTiles(deck, players)

	return &MahjongState{
		MatchID:        matchID,
		Players:        players,
		CurrentTurn:    players[0],
		DeckSize:       len(remainingDeck),
		Hands:          hands,
		Revealed:       make(map[string][][]Tile),
		Discards:       make([]Tile, 0),
		AITakeover:     make(map[string]bool),
		PendingActions: make(map[string][]string),
		VoidedSuits:    make(map[string]TileType),
		Flowers:        make(map[string][]Tile),
		Phase:          PhasePlaying,
	}
}

// DrawTile 從牌山摸一張牌給當前玩家
func (s *MahjongState) DrawTile(deck []Tile) ([]Tile, *Tile) {
	if len(deck) == 0 {
		return deck, nil
	}

	drawn := deck[0]
	deck = deck[1:]

	s.Hands[s.CurrentTurn] = append(s.Hands[s.CurrentTurn], drawn)
	s.DeckSize = len(deck)
	s.LastAction = "draw"
	s.LastTile = &drawn

	return deck, &drawn
}

// Discard 玩家打出指定牌至棄牌池
func (s *MahjongState) Discard(playerID string, tileID int) bool {
	if s.CurrentTurn != playerID {
		return false
	}

	hand := s.Hands[playerID]
	foundIdx := -1
	for i, t := range hand {
		if t.ID == tileID {
			foundIdx = i
			break
		}
	}

	if foundIdx == -1 {
		return false
	}

	discardedTile := hand[foundIdx]
	s.Hands[playerID] = append(hand[:foundIdx], hand[foundIdx+1:]...)
	s.Discards = append(s.Discards, discardedTile)

	s.LastAction = "discard"
	s.LastTile = &discardedTile
	s.LastDiscarder = playerID

	// 打牌後自動檢測其他玩家的中斷機會（碰/槓/胡）
	s.checkInterrupts(discardedTile, playerID)

	return true
}

// NextTurn 輪到下一位玩家
func (s *MahjongState) NextTurn() {
	idx := -1
	for i, p := range s.Players {
		if p == s.CurrentTurn {
			idx = i
			break
		}
	}
	if idx >= 0 {
		s.CurrentTurn = s.Players[(idx+1)%len(s.Players)]
	}
}

// ── 碰/槓/吃 核心邏輯 ──

// checkInterrupts 打牌後檢測其他玩家的中斷機會
func (s *MahjongState) checkInterrupts(discarded Tile, discarderID string) {
	s.PendingActions = make(map[string][]string)
	s.InterruptTile = &discarded

	for _, pid := range s.Players {
		if pid == discarderID {
			continue
		}

		hand := s.Hands[pid]
		var actions []string

		// 檢查是否可以碰
		if canPong(hand, discarded) {
			actions = append(actions, "pong")
		}

		// 檢查是否可以明槓
		if canMingKong(hand, discarded) {
			actions = append(actions, "kong")
		}

		// 檢查是否可以吃（僅下家）
		if s.isNextPlayer(discarderID, pid) && canChow(hand, discarded) {
			actions = append(actions, "chow")
		}

		// 檢查是否可以胡（榮和）
		if canWinWith(hand, discarded) {
			actions = append(actions, "win")
		}

		if len(actions) > 0 {
			s.PendingActions[pid] = actions
		}
	}
}

// HasPendingActions 是否有等待中的中斷操作
func (s *MahjongState) HasPendingActions() bool {
	return len(s.PendingActions) > 0
}

// ResolvePendingAction 解析玩家的中斷決策
// 回傳是否成功執行
func (s *MahjongState) ResolvePendingAction(playerID string, actionType string, deck []Tile) ([]Tile, bool) {
	allowed, ok := s.PendingActions[playerID]
	if !ok || s.InterruptTile == nil {
		return deck, false
	}

	// 檢查是否為合法操作
	valid := false
	for _, a := range allowed {
		if a == actionType {
			valid = true
			break
		}
	}
	if !valid {
		return deck, false
	}

	tile := *s.InterruptTile

	switch actionType {
	case "pong":
		deck = s.executePong(playerID, tile, deck)
	case "kong":
		deck = s.executeKong(playerID, tile, deck)
	case "chow":
		// Chow 需要額外的牌ID參數，這裡簡化處理
		deck = s.executeChow(playerID, tile, deck)
	case "win":
		s.executeWin(playerID, tile)
	case "pass":
		// 放棄操作
	}

	// 清除此玩家的待決操作
	delete(s.PendingActions, playerID)

	// 如果所有玩家都已決定，清除中斷狀態
	if len(s.PendingActions) == 0 {
		s.InterruptTile = nil
	}

	return deck, true
}

// executePong 執行碰牌
func (s *MahjongState) executePong(playerID string, tile Tile, deck []Tile) []Tile {
	// 從手牌中找到 2 張相同的牌
	hand := s.Hands[playerID]
	var newHand []Tile
	matched := 0
	var pongTiles []Tile

	for _, t := range hand {
		if t.Type == tile.Type && t.Value == tile.Value && matched < 2 {
			pongTiles = append(pongTiles, t)
			matched++
		} else {
			newHand = append(newHand, t)
		}
	}

	if matched < 2 {
		return deck // 碰牌失敗
	}

	// 加入碰的那張牌
	pongTiles = append(pongTiles, tile)

	// 從棄牌池移除被碰的牌
	s.removeLastDiscard()

	// 更新狀態
	s.Hands[playerID] = newHand
	s.Revealed[playerID] = append(s.Revealed[playerID], pongTiles)
	s.CurrentTurn = playerID
	s.LastAction = "pong"

	return deck
}

// executeKong 執行明槓
func (s *MahjongState) executeKong(playerID string, tile Tile, deck []Tile) []Tile {
	hand := s.Hands[playerID]
	var newHand []Tile
	matched := 0
	var kongTiles []Tile

	for _, t := range hand {
		if t.Type == tile.Type && t.Value == tile.Value && matched < 3 {
			kongTiles = append(kongTiles, t)
			matched++
		} else {
			newHand = append(newHand, t)
		}
	}

	if matched < 3 {
		return deck
	}

	kongTiles = append(kongTiles, tile)
	s.removeLastDiscard()

	s.Hands[playerID] = newHand
	s.Revealed[playerID] = append(s.Revealed[playerID], kongTiles)
	s.CurrentTurn = playerID
	s.LastAction = "kong"

	// 槓牌後補一張
	deck, _ = s.DrawTile(deck)

	return deck
}

// executeChow 執行吃牌（簡化版：找到能組成順子的兩張牌）
func (s *MahjongState) executeChow(playerID string, tile Tile, deck []Tile) []Tile {
	if isHonor(tile.Type) {
		return deck // 字牌不能吃
	}

	hand := s.Hands[playerID]
	// 找到能和 tile 組成順子的兩張牌
	chowPairs := findChowPairs(hand, tile)
	if len(chowPairs) == 0 {
		return deck
	}

	// 使用第一種可能的組合
	pair := chowPairs[0]
	var newHand []Tile

	usedFirst, usedSecond := false, false
	for _, t := range hand {
		if !usedFirst && t.ID == pair[0] {
			usedFirst = true
			continue
		}
		if !usedSecond && t.ID == pair[1] {
			usedSecond = true
			continue
		}
		newHand = append(newHand, t)
	}

	// 構建順子（排序）
	var chowSet []Tile
	for _, t := range hand {
		if t.ID == pair[0] || t.ID == pair[1] {
			chowSet = append(chowSet, t)
		}
	}
	chowSet = append(chowSet, tile)
	sort.Slice(chowSet, func(i, j int) bool { return chowSet[i].Value < chowSet[j].Value })

	s.removeLastDiscard()
	s.Hands[playerID] = newHand
	s.Revealed[playerID] = append(s.Revealed[playerID], chowSet)
	s.CurrentTurn = playerID
	s.LastAction = "chow"

	return deck
}

// executeWin 執行胡牌
func (s *MahjongState) executeWin(playerID string, tile Tile) {
	s.Hands[playerID] = append(s.Hands[playerID], tile)
	s.removeLastDiscard()
	s.CurrentTurn = playerID
	s.LastAction = "win"
	s.LastTile = &tile
}

// ── 暗槓 & 自摸胡 ──

// CheckSelfKong 檢測是否可以暗槓（手中 4 張相同）
func (s *MahjongState) CheckSelfKong(playerID string) []Tile {
	counts := TileCounts(s.Hands[playerID])
	var kongTiles []Tile
	for suit, vals := range counts {
		for val, c := range vals {
			if c == 4 {
				kongTiles = append(kongTiles, Tile{Type: suit, Value: val})
			}
		}
	}
	return kongTiles
}

// ExecuteSelfKong 執行暗槓
func (s *MahjongState) ExecuteSelfKong(playerID string, tile Tile, deck []Tile) []Tile {
	hand := s.Hands[playerID]
	var newHand []Tile
	var kongTiles []Tile

	for _, t := range hand {
		if t.Type == tile.Type && t.Value == tile.Value {
			kongTiles = append(kongTiles, t)
		} else {
			newHand = append(newHand, t)
		}
	}

	if len(kongTiles) != 4 {
		return deck
	}

	s.Hands[playerID] = newHand
	s.Revealed[playerID] = append(s.Revealed[playerID], kongTiles)
	s.LastAction = "self_kong"

	// 暗槓後補牌
	deck, _ = s.DrawTile(deck)

	return deck
}

// CheckSelfWin 檢測是否可以自摸胡
func (s *MahjongState) CheckSelfWin(playerID string) bool {
	return CheckWin(s.Hands[playerID])
}

// ── 工具函數 ──

func (s *MahjongState) isNextPlayer(from, target string) bool {
	fromIdx := -1
	for i, p := range s.Players {
		if p == from {
			fromIdx = i
			break
		}
	}
	if fromIdx < 0 {
		return false
	}
	nextIdx := (fromIdx + 1) % len(s.Players)
	return s.Players[nextIdx] == target
}

func (s *MahjongState) removeLastDiscard() {
	if len(s.Discards) > 0 {
		s.Discards = s.Discards[:len(s.Discards)-1]
	}
}

// canPong 是否可以碰（手中有 2 張同牌）
func canPong(hand []Tile, tile Tile) bool {
	count := 0
	for _, t := range hand {
		if t.Type == tile.Type && t.Value == tile.Value {
			count++
		}
	}
	return count >= 2
}

// canMingKong 是否可以明槓（手中有 3 張同牌）
func canMingKong(hand []Tile, tile Tile) bool {
	count := 0
	for _, t := range hand {
		if t.Type == tile.Type && t.Value == tile.Value {
			count++
		}
	}
	return count >= 3
}

// CanChowWith 是否可以吃（exported 版本，供規則檔使用）
func CanChowWith(hand []Tile, tile Tile) bool {
	return canChow(hand, tile)
}

// canChow 是否可以吃（手中有能組成順子的兩張牌）
func canChow(hand []Tile, tile Tile) bool {
	return len(findChowPairs(hand, tile)) > 0
}

// canWinWith 加上一張牌後是否能胡
func canWinWith(hand []Tile, tile Tile) bool {
	testHand := make([]Tile, len(hand))
	copy(testHand, hand)
	testHand = append(testHand, tile)
	return CheckWin(testHand)
}

// findChowPairs 找到能與目標牌組成順子的手牌組合
// 回傳 [][2]int，每個元素是兩張手牌的 ID
func findChowPairs(hand []Tile, tile Tile) [][2]int {
	if isHonor(tile.Type) {
		return nil
	}

	var results [][2]int
	val := tile.Value
	suit := tile.Type

	// 三種可能的順子：(val-2,val-1,val), (val-1,val,val+1), (val,val+1,val+2)
	combos := [][2]int{{val - 2, val - 1}, {val - 1, val + 1}, {val + 1, val + 2}}

	for _, combo := range combos {
		if combo[0] < 1 || combo[1] > 9 {
			continue
		}

		id1, id2 := -1, -1
		for _, t := range hand {
			if t.Type == suit && t.Value == combo[0] && id1 == -1 {
				id1 = t.ID
			}
			if t.Type == suit && t.Value == combo[1] && id2 == -1 {
				id2 = t.ID
			}
		}

		if id1 != -1 && id2 != -1 {
			results = append(results, [2]int{id1, id2})
		}
	}

	return results
}

// ── 四川定缺 ──

// DeclareVoidSuit 玩家宣佈定缺花色（四川血戰必須）
func (s *MahjongState) DeclareVoidSuit(playerID string, suit TileType) bool {
	// 只能缺數牌（萬/筒/條），不能缺字牌
	if suit != Character && suit != Bamboo && suit != Dot {
		return false
	}
	// 不能重複宣佈
	if _, already := s.VoidedSuits[playerID]; already {
		return false
	}

	s.VoidedSuits[playerID] = suit

	// 檢查是否所有玩家都已定缺
	if len(s.VoidedSuits) == len(s.Players) {
		s.Phase = PhasePlaying
	}

	return true
}

// HasVoidedSuitInHand 檢查玩家手中是否還有缺門花色的牌（四川終局罰分用）
func (s *MahjongState) HasVoidedSuitInHand(playerID string) bool {
	voidedSuit, ok := s.VoidedSuits[playerID]
	if !ok {
		return false
	}
	for _, t := range s.Hands[playerID] {
		if t.Type == voidedSuit {
			return true
		}
	}
	return false
}

// CanWinWithVoidedSuit 四川定缺：手中有缺門花色的牌不能胡
func (s *MahjongState) CanWinWithVoidedSuit(playerID string) bool {
	return !s.HasVoidedSuitInHand(playerID)
}

// ── 台灣補花 ──

// HandleFlowerDraw 台灣補花：如果摸到花牌，自動亮出並補牌
// 回傳更新後的牌山和是否有花牌被補
func (s *MahjongState) HandleFlowerDraw(playerID string, deck []Tile) ([]Tile, bool) {
	replaced := false

	for {
		hand := s.Hands[playerID]
		flowerIdx := -1

		// 找手牌中的花牌
		for i, t := range hand {
			if t.Type == Flower {
				flowerIdx = i
				break
			}
		}

		if flowerIdx == -1 {
			break // 沒有花牌了
		}

		// 取出花牌
		flowerTile := hand[flowerIdx]
		s.Hands[playerID] = append(hand[:flowerIdx], hand[flowerIdx+1:]...)

		// 收入花牌區
		s.Flowers[playerID] = append(s.Flowers[playerID], flowerTile)

		// 補一張牌
		if len(deck) == 0 {
			break
		}
		newTile := deck[0]
		deck = deck[1:]
		s.Hands[playerID] = append(s.Hands[playerID], newTile)
		s.DeckSize = len(deck)
		replaced = true

		// 如果補到的還是花牌，繼續補（循環會處理）
	}

	return deck, replaced
}

// CountFlowers 計算玩家的花牌數量（台灣規則花牌加番用）
func (s *MahjongState) CountFlowers(playerID string) int {
	return len(s.Flowers[playerID])
}
