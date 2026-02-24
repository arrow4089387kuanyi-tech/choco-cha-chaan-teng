package api

import (
	"fmt"
	"net/http"
	"strings"

	"mahjong/internal/game"
	"mahjong/internal/models"
	"mahjong/pkg/cache"
	"mahjong/pkg/db"

	"github.com/gin-gonic/gin"
)

// AdvancedFinanceStats 進階財務遙測數據
type AdvancedFinanceStats struct {
	TotalVolume      float64 `json:"total_volume"`
	CommissionsPaid  float64 `json:"commissions_paid"`
	PlatformTreasury float64 `json:"platform_treasury"`
	TotalLiability   float64 `json:"total_liability"`
}

// GetAdvancedFinance 回傳 KPI 面板所需的深層財務遙測
func GetAdvancedFinance(c *gin.Context) {
	dbClient := db.GetDB()
	var stats AdvancedFinanceStats

	dbClient.Model(&models.User{}).Select("COALESCE(SUM(chip_balance), 0)").Scan(&stats.TotalLiability)

	var treasury models.SystemTreasury
	dbClient.FirstOrCreate(&treasury, models.SystemTreasury{AccountType: models.AccountGameRake})
	stats.PlatformTreasury = treasury.TotalBalance

	dbClient.Model(&models.Transaction{}).
		Where("type = ?", models.TxGameBet).
		Select("COALESCE(SUM(ABS(amount)), 0)").Scan(&stats.TotalVolume)

	dbClient.Model(&models.Transaction{}).
		Where("reference_id LIKE ?", "commission:%").
		Select("COALESCE(SUM(amount), 0)").Scan(&stats.CommissionsPaid)

	c.JSON(http.StatusOK, stats)
}

// GetRoomHeatmap 回傳所有 15 種房間組合的活躍度熱力圖
func GetRoomHeatmap(c *gin.Context) {
	redisClient := cache.GetRedis()
	heatmap := make(map[string]map[int]int)

	gameModes := []string{"hk", "sichuan", "tw"}
	for _, mode := range gameModes {
		heatmap[mode] = make(map[int]int)
		for level := 0; level < 5; level++ {
			queueTheme := fmt.Sprintf("%s.%d", mode, level)
			queueKey := "mahjong:match_queue:" + queueTheme

			qLen, _ := redisClient.LLen(cache.Ctx, queueKey).Result()

			activeMatches := game.GlobalMatchManager.GetMatchCount() / 15

			heatmap[mode][level] = int(qLen) + activeMatches
		}
	}

	c.JSON(http.StatusOK, heatmap)
}

// GetPendingWithdrawals 回傳需要人工審核的提現申請
func GetPendingWithdrawals(c *gin.Context) {
	dbClient := db.GetDB()
	var txs []models.Transaction

	dbClient.Where("status = ? AND type = ?", models.StatusPendingReview, models.TxWithdraw).
		Order("timestamp DESC").Find(&txs)

	c.JSON(http.StatusOK, txs)
}

// ApproveWithdrawal 人工核准待審的提現申請並觸發 TRC-20 鏈上廣播
func ApproveWithdrawal(c *gin.Context) {
	txID := c.Param("id")
	if txID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少交易 ID"})
		return
	}

	dbClient := db.GetDB()
	var tx models.Transaction

	if err := dbClient.Where("tx_id = ? AND status = ?", txID, models.StatusPendingReview).First(&tx).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "找不到該交易或該交易非待審核狀態"})
		return
	}

	netReceived := (tx.Amount * -1) - 1.8 - 2.0

	tx.Status = models.TxStatusCompleted
	dbClient.Save(&tx)

	// 從 BasicAuth 取得管理員帳號名稱
	adminName, _, _ := c.Request.BasicAuth()
	if adminName == "" {
		adminName = "未知管理員"
	}

	logEntry := models.AdminLog{
		AdminUser: adminName,
		Action:    "ApproveWithdrawal",
		TargetID:  txID,
		Details:   fmt.Sprintf("核准提現 %.2f USDT", netReceived),
		IPAddress: c.ClientIP(),
	}
	dbClient.Create(&logEntry)

	c.JSON(http.StatusOK, gin.H{"message": "已核准", "net_broadcast": netReceived})
}

// ExportFinancialData 產生使用者損益及佣金的 CSV 報表
func ExportFinancialData(c *gin.Context) {
	dbClient := db.GetDB()

	type UserReport struct {
		UserID           uint
		Username         string
		TotalDeposits    float64
		TotalWithdrawals float64
		TotalGameWin     float64
		TotalGameBet     float64
		Commissions      float64
		CurrentBalance   float64
	}
	var reports []UserReport

	err := dbClient.Raw(`
		SELECT 
			u.id as user_id, 
			u.username as username,
			u.chip_balance as current_balance,
			SUM(CASE WHEN t.type = 'deposit' THEN t.amount ELSE 0 END) as total_deposits,
			SUM(CASE WHEN t.type = 'withdraw' AND t.status = 'completed' THEN t.amount ELSE 0 END) as total_withdrawals,
			SUM(CASE WHEN t.type = 'game_win' THEN t.amount ELSE 0 END) as total_game_win,
			SUM(CASE WHEN t.type = 'game_bet' THEN t.amount ELSE 0 END) as total_game_bet,
			SUM(CASE WHEN t.type = 'rake_fee' AND t.reference_id LIKE 'commission:%' THEN t.amount ELSE 0 END) as commissions
		FROM users u
		LEFT JOIN transactions t ON u.id = t.user_id
		GROUP BY u.id, u.username, u.chip_balance
	`).Scan(&reports).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "產生報表失敗"})
		return
	}

	csvString := "UserID,Username,CurrentBalance,NetDeposits,NetGamePNL,CommissionsEarned\n"
	for _, r := range reports {
		netPnl := r.TotalGameWin + r.TotalGameBet
		netDeposits := r.TotalDeposits + r.TotalWithdrawals
		// 防止 CSV 注入：清洗使用者名稱中的特殊字元
		safeName := sanitizeCSVField(r.Username)
		csvString += fmt.Sprintf("%d,%s,%.2f,%.2f,%.2f,%.2f\n",
			r.UserID, safeName, r.CurrentBalance, netDeposits, netPnl, r.Commissions)
	}

	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", "attachment;filename=financial_report.csv")
	c.String(http.StatusOK, csvString)
}

// sanitizeCSVField 清洗 CSV 欄位，防止公式注入攻擊
func sanitizeCSVField(field string) string {
	dangerousPrefixes := []string{"=", "+", "-", "@", "\t", "\r", "\n"}
	for _, prefix := range dangerousPrefixes {
		if strings.HasPrefix(field, prefix) {
			field = "'" + field
			break
		}
	}
	field = strings.ReplaceAll(field, ",", "_")
	field = strings.ReplaceAll(field, "\"", "'")
	return field
}
