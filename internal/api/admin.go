package api

import (
	"mahjong/internal/game"
	"mahjong/internal/models"
	"mahjong/internal/ws"
	"mahjong/pkg/db"
	"net/http"

	"github.com/gin-gonic/gin"
)

// AdminStats 管理儀表板所需的即時營運數據
type AdminStats struct {
	ActiveConnections int     `json:"active_connections"`
	ActiveMatches     int     `json:"active_matches"`
	TotalLiability    float64 `json:"total_liability"`
	PlatformTreasury  float64 `json:"platform_treasury"`
}

// GetAdminStats 回傳系統總體營運狀態
func GetAdminStats(c *gin.Context) {
	stats := AdminStats{}

	// 取得線上 WebSocket 連線數（使用執行緒安全方法）
	if ws.GlobalHub != nil {
		stats.ActiveConnections = ws.GlobalHub.ConnectionCount()
	}

	// 取得活躍牌桌數
	stats.ActiveMatches = game.GlobalMatchManager.GetMatchCount()

	// 取得財務資料（玩家總負債）
	dbClient := db.GetDB()
	var totalChips float64
	dbClient.Model(&models.User{}).Select("COALESCE(SUM(chip_balance), 0)").Scan(&totalChips)
	stats.TotalLiability = totalChips

	// 取得平台手續費金庫
	var treasury models.SystemTreasury
	dbClient.FirstOrCreate(&treasury, models.SystemTreasury{AccountType: models.AccountGameRake})
	stats.PlatformTreasury = treasury.TotalBalance

	c.JSON(http.StatusOK, stats)
}
