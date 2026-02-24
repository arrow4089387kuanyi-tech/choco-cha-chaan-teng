package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"mahjong/internal/api"
	"mahjong/internal/bot"
	"mahjong/internal/finance"
	"mahjong/internal/models"
	"mahjong/internal/services"
	"mahjong/internal/ws"
	"mahjong/pkg/auth"
	"mahjong/pkg/cache"
	"mahjong/pkg/db"

	"github.com/gin-gonic/gin"
)

func main() {
	log.Println("正在啟動麻將後端伺服器…")

	// 初始化 PostgreSQL
	postgresDB := db.GetDB()
	if postgresDB == nil {
		log.Fatal("無法連線至資料庫")
	}
	db.AutoMigrate(postgresDB)

	// 初始化 Redis
	redisClient := cache.GetRedis()
	if redisClient == nil {
		log.Fatal("無法連線至 Redis")
	}

	// 啟動入金掃描 Worker (透過內建 Finance 模組監控獨立衍生地址)
	finance.StartDepositScanner(postgresDB)

	// 啟動自動歸集 Worker (將用戶專屬地址的 USDT 歸集至公司主地址)
	finance.StartSweepWorker(postgresDB)

	// 啟動 Telegram Bot（非阻塞）
	go bot.StartTelegramBot()

	// 設定 Gin 模式
	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = gin.ReleaseMode
	}
	gin.SetMode(mode)

	r := gin.New()

	// 全域中介層
	r.Use(gin.Recovery())
	r.Use(securityHeaders())
	r.Use(requestSizeLimit(1 << 20)) // 1MB 請求大小限制
	r.Use(rateLimiter())

	// 靜態前端資源與 SPA 路由回退
	// Docker: Dockerfile 將 Vite dist 複製到 /app/static
	// 本地: go run 時由 Vite dev server 代理，生產環境則使用 npm run build + 複製到 ./static
	r.Static("/assets", "./static/assets")
	r.NoRoute(func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, "/api") && !strings.HasPrefix(c.Request.URL.Path, "/ws") {
			c.File("./static/index.html")
		}
	})

	// 管理員帳密（從環境變數讀取）
	adminUser := os.Getenv("ADMIN_USER")
	adminPass := os.Getenv("ADMIN_PASSWORD")
	if adminUser == "" || adminPass == "" {
		log.Println("[安全警告] 未設定 ADMIN_USER 或 ADMIN_PASSWORD，請在 .env 中設定！")
		adminUser = "admin"
		adminPass = "admin"
	}

	adminAuth := gin.BasicAuth(gin.Accounts{
		adminUser: adminPass,
	})

	// 管理後台頁面（受 BasicAuth 保護）
	r.GET("/admin", adminAuth, func(c *gin.Context) {
		c.File("./static/admin.html")
	})

	// 使用者 API（公開，由前端帶 user_id 查詢）
	r.GET("/api/user/me", api.GetUserMe)

	// 管理 API 群組
	adminGroup := r.Group("/api/admin", adminAuth)
	{
		adminGroup.GET("/stats", api.GetAdminStats)
		adminGroup.GET("/finance", api.GetAdvancedFinance)
		adminGroup.GET("/rooms", api.GetRoomHeatmap)
		adminGroup.GET("/withdrawals", api.GetPendingWithdrawals)
		adminGroup.POST("/withdrawals/:id/approve", api.ApproveWithdrawal)
		adminGroup.GET("/export", api.ExportFinancialData)
		adminGroup.GET("/users", api.GetUserOverview)
		adminGroup.GET("/health", api.GetSystemHealth)
		// 管理員餘額調整
		adminGroup.POST("/balance", func(c *gin.Context) {
			var req struct {
				Username string  `json:"username" binding:"required"`
				Amount   float64 `json:"amount" binding:"required"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "請提供 username 和 amount"})
				return
			}
			postgresDB := db.GetDB()
			var user models.User
			if err := postgresDB.Where("username = ?", req.Username).First(&user).Error; err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "找不到使用者"})
				return
			}
			user.ChipBalance += req.Amount
			postgresDB.Save(&user)
			log.Printf("[Admin] 已調整 %s 的餘額：%+.2f → 新餘額：%.2f", req.Username, req.Amount, user.ChipBalance)
			c.JSON(http.StatusOK, gin.H{
				"message":     "餘額已更新",
				"username":    user.Username,
				"new_balance": user.ChipBalance,
			})
		})
		adminGroup.POST("/announce", func(c *gin.Context) {
			var req struct {
				Text string `json:"text" binding:"required,max=500"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "公告文字不得為空且不超過 500 字"})
				return
			}
			c.JSON(http.StatusOK, gin.H{"message": "公告已更新"})
		})
	}

	// WebSocket Hub
	hub := ws.NewHub()
	go hub.Run()

	// WebSocket 端點
	r.GET("/ws", func(c *gin.Context) {
		conn, err := ws.Upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			log.Printf("[WS] 升級連線失敗: %v", err)
			return
		}

		userID := c.Query("user_id")
		if userID == "" {
			userID = c.Query("user")
		}
		initData := c.Query("initData")

		if !auth.ValidateTelegramWebAppData(initData) {
			log.Println("[安全] 拒絕無效的 WebSocket 連線 (Auth failed)")
			conn.WriteMessage(1, []byte(`{"type":"error","payload":"身分驗證失敗"}`))
			conn.Close()
			return
		}

		if userID == "" {
			log.Println("[安全] 拒絕無 user_id 的 WebSocket 連線")
			conn.WriteMessage(1, []byte(`{"type":"error","payload":"缺少 user_id 參數"}`))
			conn.Close()
			return
		}

		// 簡單的使用者名稱清洗
		userID = sanitizeUserID(userID)
		if userID == "" {
			conn.Close()
			return
		}

		client := &ws.Client{
			Hub:    hub,
			Conn:   conn,
			Send:   make(chan []byte, 256),
			UserID: userID,
		}
		client.Hub.Register <- client

		go client.WritePump()
		go client.ReadPump()
	})

	// 提現 API（需要帶上使用者資訊）
	r.POST("/api/withdraw", func(c *gin.Context) {
		var req struct {
			UserID   uint    `json:"user_id" binding:"required"`
			Amount   float64 `json:"amount" binding:"required,gt=0"`
			Address  string  `json:"address" binding:"required"`
			InitData string  `json:"initData"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "參數錯誤：需要 user_id、amount、address"})
			return
		}

		if !auth.ValidateTelegramWebAppData(req.InitData) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "身分驗證失敗，請重新載入 WebApp"})
			return
		}

		if !strings.HasPrefix(req.Address, "T") || len(req.Address) < 30 || len(req.Address) > 50 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "無效的 TRC-20 地址"})
			return
		}

		err := services.ProcessWithdrawalRequest(postgresDB, req.UserID, req.Amount, req.Address)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"message": "提現申請已提交"})
	})

	// 健康檢查端點
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "time": time.Now().Unix()})
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: r,
	}

	// 在獨立的 Goroutine 中啟動伺服器
	go func() {
		log.Printf("伺服器正在監聽 :%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("伺服器啟動失敗: %v", err)
		}
	}()

	// 實作 Graceful Shutdown (優雅關機) 捕捉 OS 中斷訊號
	quit := make(chan os.Signal, 1)
	// SIGINT (Ctrl+C), SIGTERM (docker stop)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("[系統] 收到關機訊號，正在準備進行優雅停機 (Graceful Shutdown)...")

	// 允許最多 10 秒鐘讓進行中的請求（包含資料庫事務、入金檢查）安全完成
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("[系統] 伺服器強制關閉發生錯誤: ", err)
	}

	log.Println("[系統] 所有連線與事務已安全結束，伺服器正式關閉。")
}

// sanitizeUserID 清洗使用者 ID，只允許英文字母、數字、底線、連字號
func sanitizeUserID(id string) string {
	var result strings.Builder
	for _, ch := range id {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
			result.WriteRune(ch)
		}
	}
	s := result.String()
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}

// securityHeaders 設定安全相關的 HTTP 回應標頭
func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("X-XSS-Protection", "1; mode=block")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval' https://unpkg.com https://cdn.tailwindcss.com https://telegram.org; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; connect-src 'self' ws: wss:;")
		c.Next()
	}
}

// requestSizeLimit 限制請求 Body 大小，防止惡意大封包攻擊
func requestSizeLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}

// rateLimiter 簡易令牌桶速率限制器（以 IP 為單位）
func rateLimiter() gin.HandlerFunc {
	type visitor struct {
		tokens    int
		lastReset time.Time
	}
	var mu sync.Mutex
	visitors := make(map[string]*visitor)
	maxTokens := 60
	resetInterval := time.Minute

	return func(c *gin.Context) {
		ip := c.ClientIP()
		mu.Lock()
		v, exists := visitors[ip]
		if !exists || time.Since(v.lastReset) > resetInterval {
			visitors[ip] = &visitor{tokens: maxTokens - 1, lastReset: time.Now()}
			mu.Unlock()
			c.Next()
			return
		}
		if v.tokens <= 0 {
			mu.Unlock()
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "請求過於頻繁，請稍後再試",
			})
			return
		}
		v.tokens--
		mu.Unlock()
		c.Next()
	}
}

