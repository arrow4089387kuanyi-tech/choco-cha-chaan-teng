package game

import (
	"errors"
	"log"
	"sort"
	"time"

	"mahjong/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// WinType 胡牌牌型分類
type WinType string

const (
	WinStandard      WinType = "standard"       // 4 面子 + 1 雀頭
	WinSevenPairs    WinType = "seven_pairs"     // 七對子
	WinThirteenOrphs WinType = "thirteen_orphs"  // 十三么九
	WinNone          WinType = "none"
)

// WinContext 胡牌時的附加資訊
type WinContext struct {
	IsSelfDrawn bool // 自摸
	IsConcealed bool // 門前清（無明牌）
}

// CheckWin 判斷手牌是否構成有效的胡牌牌型
// 回傳胡牌類型（standard / seven_pairs / thirteen_orphs / none）
func CheckWin(hand []Tile) bool {
	return DetectWinType(hand) != WinNone
}

// DetectWinType 判斷手牌的胡牌牌型
func DetectWinType(hand []Tile) WinType {
	if len(hand) != 14 {
		return WinNone
	}

	counts := TileCounts(hand)

	// 1. 十三么九（國士無雙）
	if isThirteenOrphans(counts) {
		return WinThirteenOrphs
	}

	// 2. 七對子
	if isSevenPairs(counts) {
		return WinSevenPairs
	}

	// 3. 標準牌型：4 面子 + 1 雀頭
	if isStandardWin(counts) {
		return WinStandard
	}

	return WinNone
}

// isThirteenOrphans 十三么九：每種么九字各至少一張 + 其中任一多一張
func isThirteenOrphans(counts map[TileType]map[int]int) bool {
	// 十三么需要的牌：1萬9萬 1索9索 1筒9筒 東南西北 中發白
	required := []struct {
		suit TileType
		val  int
	}{
		{Character, 1}, {Character, 9},
		{Bamboo, 1}, {Bamboo, 9},
		{Dot, 1}, {Dot, 9},
		{Wind, 1}, {Wind, 2}, {Wind, 3}, {Wind, 4},
		{Dragon, 1}, {Dragon, 2}, {Dragon, 3},
	}

	hasPair := false
	for _, r := range required {
		c := getCount(counts, r.suit, r.val)
		if c == 0 {
			return false
		}
		if c == 2 {
			hasPair = true
		}
	}
	return hasPair
}

// isSevenPairs 七對子：7 組對子
func isSevenPairs(counts map[TileType]map[int]int) bool {
	pairs := 0
	for _, vals := range counts {
		for _, c := range vals {
			if c%2 != 0 {
				return false
			}
			pairs += c / 2
		}
	}
	return pairs == 7
}

// isStandardWin 標準胡牌：嘗試所有可能的雀頭 → 剩餘牌分組
func isStandardWin(counts map[TileType]map[int]int) bool {
	for suit, vals := range counts {
		for val, count := range vals {
			if count >= 2 {
				clone := cloneCounts(counts)
				clone[suit][val] -= 2
				if checkSetsBacktrack(clone) {
					return true
				}
			}
		}
	}
	return false
}

// checkSetsBacktrack 使用回溯法驗證剩餘牌是否能完美分組為刻子/順子
func checkSetsBacktrack(counts map[TileType]map[int]int) bool {
	// 找到第一個數量 > 0 的牌
	for suit, vals := range counts {
		var sortedVals []int
		for v, c := range vals {
			if c > 0 {
				sortedVals = append(sortedVals, v)
			}
		}
		if len(sortedVals) == 0 {
			continue
		}
		sort.Ints(sortedVals)
		val := sortedVals[0]

		// 嘗試刻子
		if counts[suit][val] >= 3 {
			counts[suit][val] -= 3
			if checkSetsBacktrack(counts) {
				counts[suit][val] += 3
				return true
			}
			counts[suit][val] += 3
		}

		// 嘗試順子（字牌不可）
		if !isHonor(suit) && counts[suit][val] >= 1 && getCount(counts, suit, val+1) >= 1 && getCount(counts, suit, val+2) >= 1 {
			counts[suit][val]--
			counts[suit][val+1]--
			counts[suit][val+2]--
			if checkSetsBacktrack(counts) {
				counts[suit][val]++
				counts[suit][val+1]++
				counts[suit][val+2]++
				return true
			}
			counts[suit][val]++
			counts[suit][val+1]++
			counts[suit][val+2]++
		}

		return false // 這張牌既不能刻子也不能順子 → 失敗
	}
	return true // 所有牌都分配完畢
}

// ────────── 計分系統（番數計算）──────────

// CalculateFan 計算胡牌手牌的番數（香港規則）
// hand: 暗牌（手中的牌），revealed: 已亮出的面子（碰/槓/吃）
func CalculateFan(hand []Tile, revealed [][]Tile) int {
	return CalculateFanWithContext(hand, revealed, WinContext{})
}

// CalculateFanWithContext 帶附加資訊的番數計算
func CalculateFanWithContext(hand []Tile, revealed [][]Tile, ctx WinContext) int {
	allTiles := collectAllTiles(hand, revealed)
	counts := TileCounts(allTiles)
	winType := DetectWinType(allTiles)

	fan := 0

	// ===== 特殊牌型（互斥，取最高）=====

	// 十三么九 = 13 番
	if winType == WinThirteenOrphs {
		return 13
	}

	// 字一色 = 10 番
	if isAllHonors(allTiles) {
		return 10
	}

	// 大三元 = 8 番
	if isDaSanYuan(counts, revealed) {
		return 8
	}

	// 清一色 = 7 番
	if isFullFlush(allTiles) {
		return 7
	}

	// 小三元 = 5 番
	if isXiaoSanYuan(counts, revealed) {
		fan = maxInt(fan, 5)
	}

	// 七對子 = 4 番
	if winType == WinSevenPairs {
		fan = maxInt(fan, 4)
	}

	// 對對胡 = 3 番
	if isAllPongs(hand, revealed) {
		fan = maxInt(fan, 3)
	}

	// 混一色 = 3 番
	if isHalfFlush(allTiles) {
		fan = maxInt(fan, 3)
	}

	// ===== 加番型（可疊加）=====

	// 門前清自摸 = +1 番
	if ctx.IsConcealed && ctx.IsSelfDrawn {
		fan++
	}

	// 自摸 = +1 番
	if ctx.IsSelfDrawn {
		fan++
	}

	// 箭牌刻子：中/發/白 各 +1 番
	fan += countDragonPongs(counts, revealed)

	// 風牌刻子（場風/門風）：各 +1 番
	// 簡化：任何風牌刻子都 +1
	fan += countWindPongs(counts, revealed)

	// 平胡 = 1 番（保底）
	if fan == 0 {
		if isPingHu(hand, revealed) {
			fan = 1
		}
	}

	// 雞胡（無番）= 保底 1 番
	if fan == 0 {
		fan = 1
	}

	// 最高限制 13 番（封頂）
	if fan > 13 {
		fan = 13
	}

	return fan
}

// ────────── 番型判定函數 ──────────

// isAllPongs 對對胡：全刻子 + 1 雀頭
func isAllPongs(hand []Tile, revealed [][]Tile) bool {
	// 檢查明牌是否全為刻子/槓
	for _, set := range revealed {
		if len(set) < 3 {
			return false
		}
		if set[0].Type != set[1].Type || set[0].Value != set[1].Value {
			return false
		}
	}

	// 暗牌部分也必須全為刻子 + 1 雀頭
	counts := TileCounts(hand)
	pairs := 0
	for _, vals := range counts {
		for _, c := range vals {
			if c == 1 {
				return false // 落單的牌 → 不是對對胡
			}
			if c == 2 {
				pairs++
			}
			// c == 3 (刻子) 或 c == 4 (暗槓) 都OK
		}
	}
	return pairs == 1
}

// isPingHu 平胡：全順子，無字牌
func isPingHu(hand []Tile, revealed [][]Tile) bool {
	for _, set := range revealed {
		if len(set) != 3 {
			return false
		}
		if set[0].Type != set[1].Type || set[0].Value == set[1].Value {
			return false // 刻子 → not 平胡
		}
	}
	for _, t := range hand {
		if isHonor(t.Type) {
			return false
		}
	}
	return true
}

// isAllHonors 字一色：全部是字牌
func isAllHonors(tiles []Tile) bool {
	for _, t := range tiles {
		if !isHonor(t.Type) {
			return false
		}
	}
	return true
}

// isFullFlush 清一色：只有一種花色數牌
func isFullFlush(tiles []Tile) bool {
	var suit TileType
	for _, t := range tiles {
		if isHonor(t.Type) {
			return false // 有字牌 → 不是清一色
		}
		if suit == "" {
			suit = t.Type
		} else if t.Type != suit {
			return false // 兩種花色 → 不是清一色
		}
	}
	return suit != ""
}

// isHalfFlush 混一色：一種花色數牌 + 字牌
func isHalfFlush(tiles []Tile) bool {
	var numSuit TileType
	hasHonor := false
	for _, t := range tiles {
		if isHonor(t.Type) {
			hasHonor = true
			continue
		}
		if numSuit == "" {
			numSuit = t.Type
		} else if t.Type != numSuit {
			return false // 兩種數牌花色 → 不是混一色
		}
	}
	return hasHonor && numSuit != ""
}

// isDaSanYuan 大三元：中發白各有一組刻子
func isDaSanYuan(counts map[TileType]map[int]int, revealed [][]Tile) bool {
	for dragonVal := 1; dragonVal <= 3; dragonVal++ {
		if !hasPongOrKong(counts, revealed, Dragon, dragonVal) {
			return false
		}
	}
	return true
}

// isXiaoSanYuan 小三元：2 組箭牌刻 + 1 箭牌雀頭
func isXiaoSanYuan(counts map[TileType]map[int]int, revealed [][]Tile) bool {
	pongs := 0
	pairs := 0
	for dragonVal := 1; dragonVal <= 3; dragonVal++ {
		if hasPongOrKong(counts, revealed, Dragon, dragonVal) {
			pongs++
		} else if getCount(counts, Dragon, dragonVal) >= 2 {
			pairs++
		}
	}
	return pongs == 2 && pairs == 1
}

// countDragonPongs 計算箭牌刻子數量（中/發/白各 +1 番）
func countDragonPongs(counts map[TileType]map[int]int, revealed [][]Tile) int {
	n := 0
	for dragonVal := 1; dragonVal <= 3; dragonVal++ {
		if hasPongOrKong(counts, revealed, Dragon, dragonVal) {
			n++
		}
	}
	return n
}

// countWindPongs 計算風牌刻子數量
func countWindPongs(counts map[TileType]map[int]int, revealed [][]Tile) int {
	n := 0
	for windVal := 1; windVal <= 4; windVal++ {
		if hasPongOrKong(counts, revealed, Wind, windVal) {
			n++
		}
	}
	return n
}

// ────────── 工具函數 ──────────

// TileCounts 建立牌面計數
func TileCounts(tiles []Tile) map[TileType]map[int]int {
	counts := make(map[TileType]map[int]int)
	for _, t := range tiles {
		if counts[t.Type] == nil {
			counts[t.Type] = make(map[int]int)
		}
		counts[t.Type][t.Value]++
	}
	return counts
}

// cloneCounts 深複製
func cloneCounts(original map[TileType]map[int]int) map[TileType]map[int]int {
	clone := make(map[TileType]map[int]int)
	for suit, vals := range original {
		clone[suit] = make(map[int]int)
		for v, c := range vals {
			clone[suit][v] = c
		}
	}
	return clone
}

// getCount 安全取得計數
func getCount(counts map[TileType]map[int]int, suit TileType, val int) int {
	if counts[suit] == nil {
		return 0
	}
	return counts[suit][val]
}

// isHonor 字牌判定
func isHonor(suit TileType) bool {
	return suit == Wind || suit == Dragon || suit == Flower
}

// hasPongOrKong 判斷某張牌是否有刻子或槓
func hasPongOrKong(counts map[TileType]map[int]int, revealed [][]Tile, suit TileType, val int) bool {
	// 檢查明牌
	for _, set := range revealed {
		if len(set) >= 3 && set[0].Type == suit && set[0].Value == val && set[0].Value == set[1].Value {
			return true
		}
	}
	// 檢查暗牌（3 張以上同牌 = 暗刻）
	return getCount(counts, suit, val) >= 3
}

// collectAllTiles 合併暗牌與明牌
func collectAllTiles(hand []Tile, revealed [][]Tile) []Tile {
	all := make([]Tile, len(hand))
	copy(all, hand)
	for _, set := range revealed {
		all = append(all, set...)
	}
	return all
}

// maxInt 取較大值（避免 Go 1.21+ builtin 衝突）
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// RakeCalculationResult 放抽水計算的共通資料結構
type RakeCalculationResult struct {
	WinnerReceive float64
	PlatformRake  float64
	ReferrerRake  float64
}

// CalculateActionRake 針對金錢變動計算抽水與推薦人分潤
// feeRate: 費率 (0.03, 0.05, 0.08 等)
// amount: 獲利方的總贏分（或總淨利）
// hasReferrer: 是否有推薦人
func CalculateActionRake(amount float64, feeRate float64, hasReferrer bool) RakeCalculationResult {
	if amount <= 0 {
		return RakeCalculationResult{WinnerReceive: amount}
	}

	rake := amount * feeRate
	refRake := 0.0
	if hasReferrer {
		// 推薦人分潤為總抽水的 10%
		refRake = rake * 0.10 
	}
	platformRake := rake - refRake

	return RakeCalculationResult{
		WinnerReceive: amount - rake,
		PlatformRake:  platformRake,
		ReferrerRake:  refRake,
	}
}

// SettleImmediateAction 處理「旺角冰室」即時扣除 (槓牌/胡牌時的金錢變動)
// 若有玩家餘額 <= 0，傳回 ErrBankrupt 供中介層處理終局
var ErrBankrupt = errors.New("player bankrupt")

func SettleImmediateAction(db *gorm.DB, matchID string, winnerID uint, amount float64, losers []uint) error {
	// 旺角冰室設定 3%
	feeRate := 0.03 
	var isBankrupt bool

	err := db.Transaction(func(tx *gorm.DB) error {
		var winner models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", winnerID).First(&winner).Error; err != nil {
			return err
		}

		hasReferrer := winner.ReferrerID != nil
		rakeRes := CalculateActionRake(amount, feeRate, hasReferrer)

		// 扣除輸家金錢
		lossPerLoser := amount / float64(len(losers))
		for _, loserID := range losers {
			var loser models.User
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", loserID).First(&loser).Error; err == nil {
				loser.ChipBalance -= lossPerLoser
				if loser.ChipBalance <= 0 {
					loser.ChipBalance = 0 // 防呆，不允許真實負債寫入
					isBankrupt = true
				}
				tx.Save(&loser)
				
				tx.Create(&models.Transaction{
					UserID:      loser.ID,
					Amount:      -lossPerLoser,
					Type:        models.TxGameBet,
					ReferenceID: matchID,
				})
			}
		}

		// 贏家入金 (扣除即時抽水後)
		winner.ChipBalance += rakeRes.WinnerReceive
		if err := tx.Save(&winner).Error; err != nil {
			return err
		}
		tx.Create(&models.Transaction{
			UserID:      winner.ID,
			Amount:      rakeRes.WinnerReceive,
			Type:        models.TxGameWin,
			ReferenceID: matchID,
		})

		// 平台收益
		if rakeRes.PlatformRake > 0 {
			var treasury models.SystemTreasury
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&treasury, "account_type = ?", models.AccountGameRake).Error; err == nil {
				treasury.TotalBalance += rakeRes.PlatformRake
				treasury.UpdatedAt = time.Now()
				tx.Save(&treasury)
				
				tx.Create(&models.Transaction{
					UserID:      0,
					Amount:      rakeRes.PlatformRake,
					Type:        models.TxRakeFee,
					ReferenceID: matchID,
				})
			}
		}

		// 推薦人返傭 (即時撥入佣金錢包)
		if hasReferrer && rakeRes.ReferrerRake > 0 {
			var refUser models.User
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", *winner.ReferrerID).First(&refUser).Error; err == nil {
				refUser.CommissionBalance += rakeRes.ReferrerRake
				tx.Save(&refUser)
				
				tx.Create(&models.Transaction{
					UserID:      refUser.ID,
					Amount:      rakeRes.ReferrerRake,
					Type:        models.TxRakeFee,
					ReferenceID: "commission:" + matchID,
				})
			} else {
				log.Printf("轉帳推薦人手續費失敗: %v", err)
			}
		}

		if isBankrupt {
			tx.Model(&models.Match{}).Where("match_id = ?", matchID).Update("status", models.MatchStatusCompleted)
		}

		return nil
	})

	if err != nil {
		return err
	}
	if isBankrupt {
		return ErrBankrupt
	}
	return nil
}

// SettleEndGame 處理「重慶大排檔」(5%) 和「寶島夜市」(8%) 的終局結算
// 僅在牌局完全結束後，針對贏家的「總淨利」扣除
func SettleEndGame(db *gorm.DB, matchID string, gameMode string, userNetProfits map[uint]float64) error {
	feeRate := 0.05 // 預設重慶大排檔 5%
	if gameMode == "tw" {
		feeRate = 0.08 // 寶島夜市 8%
	} else if gameMode == "hk" {
		feeRate = 0.03
	}

	return db.Transaction(func(tx *gorm.DB) error {
		for userID, netProfit := range userNetProfits {
			var user models.User
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", userID).First(&user).Error; err != nil {
				continue
			}

			var finalAmount float64
			var platformRake float64
			var referrerRake float64

			// 僅針對總淨利大於 0 的贏家進行抽水
			if netProfit > 0 {
				hasRef := user.ReferrerID != nil
				rakeRes := CalculateActionRake(netProfit, feeRate, hasRef)
				finalAmount = rakeRes.WinnerReceive
				platformRake = rakeRes.PlatformRake
				referrerRake = rakeRes.ReferrerRake
			} else {
				finalAmount = netProfit
			}

			user.ChipBalance += finalAmount
			tx.Save(&user)

			txType := models.TxGameWin
			if finalAmount < 0 {
				txType = models.TxGameBet
			}
			tx.Create(&models.Transaction{
				UserID:      user.ID,
				Amount:      finalAmount,
				Type:        txType,
				ReferenceID: matchID,
			})

			if platformRake > 0 {
				var treasury models.SystemTreasury
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&treasury, "account_type = ?", models.AccountGameRake).Error; err == nil {
					treasury.TotalBalance += platformRake
					treasury.UpdatedAt = time.Now()
					tx.Save(&treasury)
					tx.Create(&models.Transaction{
						UserID:      0,
						Amount:      platformRake,
						Type:        models.TxRakeFee,
						ReferenceID: matchID,
					})
				}
			}

			if referrerRake > 0 && user.ReferrerID != nil {
				var refUser models.User
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", *user.ReferrerID).First(&refUser).Error; err == nil {
					refUser.CommissionBalance += referrerRake
					tx.Save(&refUser)
					tx.Create(&models.Transaction{
						UserID:      refUser.ID,
						Amount:      referrerRake,
						Type:        models.TxRakeFee,
						ReferenceID: "commission:" + matchID,
					})
				}
			}
		}

		tx.Model(&models.Match{}).Where("match_id = ?", matchID).Update("status", models.MatchStatusCompleted)
		return nil
	})
}
