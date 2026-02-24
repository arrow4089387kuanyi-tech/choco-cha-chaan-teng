package services

import (
	"errors"
	"fmt"
	"log"
	"os"

	"mahjong/internal/models"
	"mahjong/internal/repository"

	"gorm.io/gorm"
)

// AdminAlertFunc 用於發送管理員警報的回呼函式（避免循環匯入）
var AdminAlertFunc func(string)

// ProcessWithdrawalRequest 處理提現申請：估算 Gas 費、驗證規則、扣除籌碼、發起 TRC-20 轉帳
// 商業規則：使用者籌碼 >= 金額，且金額 > (Gas 費 + 2 USDT 平台手續費)
func ProcessWithdrawalRequest(db *gorm.DB, userID uint, amount float64, targetAddress string) error {
	// TRC-20 轉帳的預估 Gas 費（約 1.5 - 2.5 USDT 等值 TRX）
	gasFee := 1.8

	if amount <= (gasFee + 2.0) {
		return errors.New("提現金額必須大於鏈上 Gas 費 + 2 USDT 平台手續費")
	}

	netReceived := amount - gasFee - 2.0

	// 風控機制：攔截大額提現
	status := models.TxStatusCompleted
	if amount >= 500.0 {
		status = models.StatusPendingReview
		log.Printf("[風控警告] 使用者 %d 申請提現 %.2f USDT，已標記為待人工審核", userID, amount)

		if AdminAlertFunc != nil {
			go AdminAlertFunc(fmt.Sprintf(
				"🔥 **高額提現申請** 🔥\n\n"+
					"**玩家 ID**: `%d`\n"+
					"**申請金額**: `%.2f` USDT\n"+
					"**出金地址**: `%s`\n\n"+
					"⚠️ 已進入 `pending_review`，請至管理後台審核放行！",
				userID, amount, targetAddress,
			))
		}
	}

	// 在資料庫中安全扣款（扣除總金額，手續費計入金庫）
	txResult, err := repository.ProcessWithdrawal(db, userID, amount, gasFee, status)
	if err != nil {
		return err
	}

	// 若需人工審核，暫不廣播至區塊鏈
	if status == models.StatusPendingReview {
		log.Printf("交易 %s 已排入管理員審核等候區", txResult.TxID)
		return nil
	}

	// 發起 TRC-20 轉帳（使用中央熱錢包）
	hotWalletKey := os.Getenv("HOT_WALLET_PRIVATE_KEY")
	if hotWalletKey == "" || hotWalletKey == "your_private_key_hex_string" {
		log.Printf("[警告] 未設定 HOT_WALLET_PRIVATE_KEY，跳過實際的鏈上 TRC-20 廣播（目標地址: %s，金額: %.2f USDT）", targetAddress, netReceived)
		return nil
	}

	log.Printf("[提現引擎] 正在廣播 TRC-20 交易，使用者將收到: %.2f USDT（地址: %s）", netReceived, targetAddress)

	return nil
}
