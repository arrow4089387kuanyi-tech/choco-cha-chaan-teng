package finance

import (
	"log"
	"math"
	"strconv"
	"time"

	"mahjong/internal/models"
	"mahjong/internal/repository"
	"mahjong/pkg/tron"

	"gorm.io/gorm"
)

// StartDepositScanner 啟動入金掃描 Worker
// 每 30 秒輪詢資料庫內所有擁有 DepositAddress 的使用者，並透過 TronGrid 查詢該專屬地址的入金狀況。
func StartDepositScanner(db *gorm.DB) {
	go func() {
		tronClient := tron.NewClient()

		log.Println("[入金掃描] 獨立專屬錢包掃描服務已啟動...")

		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			// 取得所有已有專屬入金地址的玩家
			var users []models.User
			if err := db.Where("deposit_address IS NOT NULL AND deposit_address != ''").Find(&users).Error; err != nil {
				log.Printf("[入金掃描] 獲取使用者名單失敗: %v", err)
				continue
			}

			// 針對每位玩家的專屬地址，向 TronGrid 查詢
			for _, user := range users {
				// 避免 API 頻率限制，加上一點延遲 (正式環境應視 API limit 調整)
				time.Sleep(200 * time.Millisecond)

				transfers, err := tronClient.GetRecentUSDTTransfers(user.DepositAddress)
				if err != nil {
					// 某些衍生出來但尚無交易紀錄的地址，TronGrid 可能會報錯 (Account not found 等等)
					// 這裡我們暫不跳出，靜默忽略即可。若需嚴格除錯可打開 Log。
					continue
				}

				// 從最舊的記錄開始處理，確保依序入帳
				for i := len(transfers) - 1; i >= 0; i-- {
					transfer := transfers[i]

					// 確保是「轉入」這個專屬地址的交易
					if transfer.To != user.DepositAddress {
						continue
					}

					// 將字串金額轉換為浮點數（USDT 精度為 6 位小數）
					rawValue, _ := strconv.ParseFloat(transfer.Value, 64)
					depositAmount := rawValue / math.Pow10(transfer.TokenInfo.Decimals)

					if depositAmount <= 0 {
						continue
					}

					// 執行資料庫入帳交易，預防 Double Spending
					err = processSafeDeposit(db, user.ID, depositAmount, transfer.TransactionID)
					if err != nil {
						if err.Error() == "deposit already processed" {
							// 該 TxID 已被記錄過，略過
							continue
						}
						log.Printf("[入金掃描][嚴重] 處理入金失敗（交易: %s）: %v", transfer.TransactionID, err)
					} else {
						log.Printf("[入金掃描] 已自動為使用者 %d 加值 %.2f USDT（來源交易: %s）", user.ID, depositAmount, transfer.TransactionID)
					}
				}
			}
		}
	}()
}

// processSafeDeposit 透過 TransactionLog 與 DB Transaction 防止 Double Spending 雙重入帳。
// 同一筆 TxID 只能被成功寫入 TransactionLog 一次。
// 注意：實際的 ChipBalance 加值由 repository.ProcessDeposit 統一處理，
// 此處僅負責 TxLog 幂等性檢查，避免雙重入帳。
func processSafeDeposit(db *gorm.DB, userID uint, amount float64, txID string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// 1. 檢查 TransactionLog 幂等性（防雙花）
		var count int64
		if err := tx.Model(&models.TransactionLog{}).Where("tx_id = ?", txID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return logError("deposit already processed")
		}

		// 2. 寫入交易日誌（確保同一 TxID 只能成功寫入一次）
		txlog := models.TransactionLog{
			TxID:   txID,
			UserID: userID,
			Amount: amount,
			Status: models.TxStatusCompleted,
		}
		if err := tx.Create(&txlog).Error; err != nil {
			return err
		}

		// 3. 透過 repository 統一處理 ChipBalance 加值 + Transaction 記錄
		//    repository.ProcessDeposit 內部已有 FOR UPDATE 鎖 + 幂等性檢查
		return repository.ProcessDeposit(tx, userID, amount, txID)
	})
}

// logError 簡單封裝錯誤
type simpleError struct{ msg string }
func (e *simpleError) Error() string { return e.msg }
func logError(msg string) error      { return &simpleError{msg} }
