package api

import (
	"mahjong/internal/models"
	"mahjong/pkg/cache"
	"mahjong/pkg/db"
	"net/http"
	"runtime"
	"time"

	"github.com/gin-gonic/gin"
)

// UserOverview 玩家總覽數據
type UserOverview struct {
	TotalUsers     int64   `json:"total_users"`
	TodayActive    int64   `json:"today_active"`
	TotalDeposits  float64 `json:"total_deposits"`
	TotalWithdraws float64 `json:"total_withdrawals"`
	TopPlayers     []TopPlayer `json:"top_players"`
}

// TopPlayer 排行榜玩家
type TopPlayer struct {
	UserID   uint    `json:"user_id"`
	Username string  `json:"username"`
	Balance  float64 `json:"balance"`
}

// SystemHealth 系統健康狀態
type SystemHealth struct {
	DBStatus    string  `json:"db_status"`
	RedisStatus string  `json:"redis_status"`
	MemoryMB    float64 `json:"memory_mb"`
	Goroutines  int     `json:"goroutines"`
	Uptime      string  `json:"uptime"`
}

var serverStartTime = time.Now()

// GetUserOverview 回傳玩家總覽數據
func GetUserOverview(c *gin.Context) {
	dbClient := db.GetDB()
	var overview UserOverview

	// 總註冊人數
	dbClient.Model(&models.User{}).Count(&overview.TotalUsers)

	// 今日活躍（最後登入在今天）
	today := time.Now().Truncate(24 * time.Hour)
	dbClient.Model(&models.User{}).Where("updated_at >= ?", today).Count(&overview.TodayActive)

	// 累計入金/出金
	dbClient.Model(&models.Transaction{}).
		Where("type = ?", models.TxDeposit).
		Select("COALESCE(SUM(amount), 0)").Scan(&overview.TotalDeposits)

	dbClient.Model(&models.Transaction{}).
		Where("type = ? AND status = ?", models.TxWithdraw, models.TxStatusCompleted).
		Select("COALESCE(SUM(ABS(amount)), 0)").Scan(&overview.TotalWithdraws)

	// Top 10 餘額最高玩家
	var topPlayers []TopPlayer
	dbClient.Model(&models.User{}).
		Select("id as user_id, username, chip_balance as balance").
		Order("chip_balance DESC").Limit(10).Find(&topPlayers)
	overview.TopPlayers = topPlayers

	c.JSON(http.StatusOK, overview)
}

// GetSystemHealth 回傳系統健康狀態
func GetSystemHealth(c *gin.Context) {
	health := SystemHealth{
		Goroutines: runtime.NumGoroutine(),
		Uptime:     time.Since(serverStartTime).Truncate(time.Second).String(),
	}

	// 記憶體
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	health.MemoryMB = float64(m.Alloc) / 1024 / 1024

	// DB 連線
	dbClient := db.GetDB()
	sqlDB, err := dbClient.DB()
	if err == nil {
		if err := sqlDB.Ping(); err == nil {
			health.DBStatus = "connected"
		} else {
			health.DBStatus = "error"
		}
	} else {
		health.DBStatus = "error"
	}

	// Redis 連線
	redisClient := cache.GetRedis()
	if redisClient != nil {
		if err := redisClient.Ping(cache.Ctx).Err(); err == nil {
			health.RedisStatus = "connected"
		} else {
			health.RedisStatus = "error"
		}
	} else {
		health.RedisStatus = "disconnected"
	}

	c.JSON(http.StatusOK, health)
}
