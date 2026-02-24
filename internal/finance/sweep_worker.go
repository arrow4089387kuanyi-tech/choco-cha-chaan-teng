package finance

import (
	"fmt"
	"log"
	"math/big"
	"os"
	"time"

	"mahjong/internal/models"
	"mahjong/internal/services"
	"mahjong/pkg/tron"

	"gorm.io/gorm"
)

// SweepConfig 歸集設定
type SweepConfig struct {
	MinUSDT      float64       // 最低歸集門檻（USDT）
	Interval     time.Duration // 掃描間隔
	MainAddress  string        // 公司主地址
	MainPrivKey  string        // 主地址私鑰（用於墊付 TRX）
}

// StartSweepWorker 啟動自動歸集 Worker
// 每隔一段時間掃描所有專屬地址，將超過門檻的 USDT 歸集到主地址
func StartSweepWorker(db *gorm.DB) {
	mainAddr := os.Getenv("TRON_MAIN_ADDRESS")
	mainPriv := os.Getenv("TRON_MAIN_PRIVKEY")

	if mainAddr == "" || mainPriv == "" {
		log.Println("[歸集] ⚠️ 未設定 TRON_MAIN_ADDRESS 或 TRON_MAIN_PRIVKEY，歸集功能停用")
		return
	}

	config := SweepConfig{
		MinUSDT:     1.0,              // 超過 1 USDT 才歸集
		Interval:    10 * time.Minute, // 每 10 分鐘掃描
		MainAddress: mainAddr,
		MainPrivKey: mainPriv,
	}

	go func() {
		tronClient := tron.NewClient()
		log.Printf("[歸集] 自動歸集服務已啟動（門檻: %.2f USDT，間隔: %s，主地址: %s）",
			config.MinUSDT, config.Interval, config.MainAddress)

		ticker := time.NewTicker(config.Interval)
		defer ticker.Stop()

		for range ticker.C {
			sweepAll(db, tronClient, config)
		}
	}()
}

func sweepAll(db *gorm.DB, client *tron.Client, config SweepConfig) {
	var users []models.User
	if err := db.Where("deposit_address IS NOT NULL AND deposit_address != ''").Find(&users).Error; err != nil {
		log.Printf("[歸集] 取得使用者列表失敗: %v", err)
		return
	}

	for _, user := range users {
		time.Sleep(500 * time.Millisecond) // API 限速

		balance, err := client.GetTRC20Balance(user.DepositAddress)
		if err != nil {
			continue // 新地址可能在鏈上還不存在
		}

		if balance < config.MinUSDT {
			continue
		}

		log.Printf("[歸集] 用戶 %d 地址 %s 有 %.2f USDT，開始歸集...",
			user.ID, user.DepositAddress, balance)

		err = sweepOne(client, user, config)
		if err != nil {
			log.Printf("[歸集][錯誤] 用戶 %d 歸集失敗: %v", user.ID, err)
		} else {
			log.Printf("[歸集] ✅ 用戶 %d 歸集 %.2f USDT 完成", user.ID, balance)
		}
	}
}

func sweepOne(client *tron.Client, user models.User, config SweepConfig) error {
	// 1. 取得用戶專屬地址的私鑰（從 Seed 派生）
	userPrivKey := user.DepositPrivateKey
	if userPrivKey == "" && user.DepositKeyIndex > 0 {
		// 從 Seed 派生
		_, privKey, err := services.DeriveKeypairFromSeed(user.DepositKeyIndex)
		if err != nil {
			return err
		}
		userPrivKey = privKey
	}
	if userPrivKey == "" {
		return nil // 沒有私鑰，跳過
	}

	// 2. 檢查専屬地址是否有足夠 TRX 支付帶寬費
	trxBalance, err := client.GetTRXBalance(user.DepositAddress)
	if err != nil {
		return err
	}

	if trxBalance < 1.0 {
		// 從主地址墊付 2 TRX（帶寬 + 微量 buffer）
		log.Printf("[歸集] 為用戶 %d 墊付 2 TRX...", user.ID)
		trxAmountSun := int64(2_000_000) // 2 TRX

		txRaw, err := client.CreateTRXTransfer(config.MainAddress, user.DepositAddress, trxAmountSun)
		if err != nil {
			return err
		}

		signedTx, err := tron.SignTransaction(txRaw, config.MainPrivKey)
		if err != nil {
			return err
		}

		txid, err := client.BroadcastTransaction(signedTx)
		if err != nil {
			return err
		}
		log.Printf("[歸集] 墊付 TRX 交易: %s，等待確認...", txid)

		// 等待確認（TRON 出塊約 3 秒）
		time.Sleep(6 * time.Second)
	}

	// 3. 查詢實際 USDT 餘額並構建 TRC-20 轉帳交易
	usdtBalance, err := client.GetTRC20Balance(user.DepositAddress)
	if err != nil {
		return err
	}
	if usdtBalance <= 0 {
		return nil
	}

	// 轉換為最小單位（6 位精度）
	amountRaw := new(big.Int)
	amountFloat := new(big.Float).SetFloat64(usdtBalance)
	multiplier := new(big.Float).SetInt64(1_000_000)
	amountFloat.Mul(amountFloat, multiplier)
	amountFloat.Int(amountRaw)

	// 構建 TRC-20 Transfer
	triggerResult, err := client.CreateTRC20Transfer(user.DepositAddress, config.MainAddress, amountRaw)
	if err != nil {
		return err
	}

	// 從 triggerResult 中取得 transaction 物件
	txObj, ok := triggerResult["transaction"].(map[string]interface{})
	if !ok {
		return fmt.Errorf("無法取得 transaction 物件")
	}

	// 簽署
	signedTx, err := tron.SignTransaction(txObj, userPrivKey)
	if err != nil {
		return err
	}

	// 廣播
	txid, err := client.BroadcastTransaction(signedTx)
	if err != nil {
		return err
	}

	log.Printf("[歸集] ✅ USDT 歸集交易: %s（%.2f USDT → %s）", txid, usdtBalance, config.MainAddress)
	return nil
}
