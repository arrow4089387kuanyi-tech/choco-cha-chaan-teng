package db

import (
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"mahjong/internal/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	instance *gorm.DB
	once     sync.Once
)

// GetDB 取得資料庫單例連線（執行緒安全）
func GetDB() *gorm.DB {
	once.Do(func() {
		instance = connectDB()
	})
	return instance
}

// InitDB 初始化 PostgreSQL 連線（已棄用，請使用 GetDB）
// 保留此函式以維持向後相容性，內部呼叫 GetDB
func InitDB() *gorm.DB {
	return GetDB()
}

// connectDB 建立 PostgreSQL 連線，含重試機制
func connectDB() *gorm.DB {
	host := envFallback("DB_HOST", "localhost")
	user := envFallback("DB_USER", os.Getenv("POSTGRES_USER"))
	password := envFallback("DB_PASSWORD", os.Getenv("POSTGRES_PASSWORD"))
	dbname := envFallback("DB_NAME", os.Getenv("POSTGRES_DB"))
	port := envFallback("DB_PORT", "5432")

	if user == "" || dbname == "" {
		log.Println("[DB] 警告: 未設定資料庫使用者或名稱 (DB_USER/POSTGRES_USER, DB_NAME/POSTGRES_DB)")
	}

	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=Asia/Taipei",
		host, user, password, dbname, port)

	newLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags),
		logger.Config{
			SlowThreshold: time.Second,
			LogLevel:      logger.Warn,
			Colorful:      true,
		},
	)

	var db *gorm.DB
	var err error

	for i := 0; i < 5; i++ {
		db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
			Logger: newLogger,
		})
		if err == nil {
			log.Println("已成功連線至 PostgreSQL")
			return db
		}
		log.Printf("連線資料庫失敗，正在重試… (%d/5)", i+1)
		time.Sleep(2 * time.Second)
	}

	log.Fatalf("重試 5 次後仍無法連線至資料庫: %v", err)
	return nil
}

// AutoMigrate 自動遷移所有資料表結構
func AutoMigrate(db *gorm.DB) {
	err := db.AutoMigrate(
		&models.User{},
		&models.Match{},
		&models.MatchPlayer{},
		&models.Transaction{},
		&models.SystemTreasury{},
		&models.AdminLog{},
		&models.TransactionLog{},
	)
	if err != nil {
		log.Fatalf("資料庫遷移失敗: %v", err)
	}

	db.FirstOrCreate(&models.SystemTreasury{AccountType: models.AccountWithdrawalFee})
	db.FirstOrCreate(&models.SystemTreasury{AccountType: models.AccountGameRake})

	log.Println("資料庫遷移完成")
}

// envFallback 讀取環境變數，若為空則返回 fallback 值
func envFallback(key, fallback string) string {
	val := os.Getenv(key)
	if val != "" {
		return val
	}
	if fallback != "" {
		return fallback
	}
	return ""
}
