package workers

import (
	"log"
	"math"
	"os"
	"strconv"
	"time"

	"mahjong/internal/models"
	"mahjong/internal/repository"
	"mahjong/pkg/db"
	"mahjong/pkg/tron"

	"gorm.io/gorm"
)

// StartDepositScanner 啟動入金掃描 Worker，定期輪詢 TronGrid 偵測 USDT 轉入
func StartDepositScanner() {
	go func() {
		postgresDB := db.GetDB()
		companyAddress := os.Getenv("COMPANY_TRON_ADDRESS")

		if companyAddress == "" || companyAddress == "TRqA........" {
			log.Println("[入金掃描] 未設定 COMPANY_TRON_ADDRESS，Worker 閒置中")
			return
		}

		tronClient := tron.NewClient()
		log.Printf("[入金掃描] 已啟動，監控地址: %s", companyAddress)

		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			transfers, err := tronClient.GetRecentUSDTTransfers(companyAddress)
			if err != nil {
				log.Printf("[入金掃描] TronGrid API 錯誤: %v", err)
				continue
			}

			// 從最舊的記錄開始處理
			for i := len(transfers) - 1; i >= 0; i-- {
				transfer := transfers[i]

				// 只處理轉入的交易
				if transfer.To != companyAddress {
					continue
				}

				// 查找綁定此發送地址的使用者
				var user models.User
				if err := postgresDB.Where("bound_tron_address = ?", transfer.From).First(&user).Error; err != nil {
					if err != gorm.ErrRecordNotFound {
						log.Printf("[入金掃描] 查詢地址 %s 時發生資料庫錯誤: %v", transfer.From, err)
					}
					continue
				}

				// 將字串金額轉換為浮點數（USDT 精度為 6 位小數）
				rawValue, _ := strconv.ParseFloat(transfer.Value, 64)
				depositAmount := rawValue / math.Pow10(transfer.TokenInfo.Decimals)

				if depositAmount <= 0 {
					continue
				}

				// 透過 PostgreSQL 交易的幂等性機制安全入帳
				err = repository.ProcessDeposit(postgresDB, user.ID, depositAmount, transfer.TransactionID)
				if err != nil {
					if err.Error() == "deposit already processed" {
						continue
					}
					log.Printf("[入金掃描][嚴重] 處理入金失敗（交易: %s）: %v", transfer.TransactionID, err)
				} else {
					log.Printf("[入金掃描] 已自動為使用者 %d 加值 %.2f USDT（來源交易: %s）", user.ID, depositAmount, transfer.TransactionID)
				}
			}
		}
	}()
}
