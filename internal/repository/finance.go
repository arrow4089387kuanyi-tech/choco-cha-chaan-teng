package repository

import (
	"errors"

	"mahjong/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ProcessDeposit 安全地將入金金額加入使用者餘額
// 使用幂等性檢查（以 txHash 為準）防止重複入帳
func ProcessDeposit(db *gorm.DB, userID uint, amount float64, txHash string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// 幂等性檢查：防止同一筆鏈上交易重複處理
		var existingTx models.Transaction
		if err := tx.Where("reference_id = ? AND type = ?", txHash, models.TxDeposit).First(&existingTx).Error; err == nil {
			return errors.New("deposit already processed")
		}

		var user models.User
		// 行級鎖：SELECT ... FOR UPDATE
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			return err
		}

		user.ChipBalance += amount
		if err := tx.Save(&user).Error; err != nil {
			return err
		}

		transaction := models.Transaction{
			UserID:      userID,
			Amount:      amount,
			Type:        models.TxDeposit,
			ReferenceID: txHash,
		}
		if err := tx.Create(&transaction).Error; err != nil {
			return err
		}

		return nil
	})
}

// ProcessWithdrawal 安全地扣除使用者餘額並記錄平台手續費至金庫
func ProcessWithdrawal(db *gorm.DB, userID uint, amount, gasFee float64, status models.TxStatus) (*models.Transaction, error) {
	var createdTx models.Transaction
	err := db.Transaction(func(tx *gorm.DB) error {
		var user models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			return err
		}

		totalDeduction := amount
		if user.ChipBalance < totalDeduction {
			return errors.New("泥碼餘額不足")
		}

		user.ChipBalance -= totalDeduction
		if err := tx.Save(&user).Error; err != nil {
			return err
		}

		// 平台手續費 2 USDT 計入金庫
		platformFee := 2.0
		var treasury models.SystemTreasury
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&treasury, "account_type = ?", models.AccountWithdrawalFee).Error; err != nil {
			return err
		}

		treasury.TotalBalance += platformFee
		if err := tx.Save(&treasury).Error; err != nil {
			return err
		}

		transaction := models.Transaction{
			UserID:      userID,
			Amount:      -totalDeduction,
			Type:        models.TxWithdraw,
			Status:      status,
			ReferenceID: "withdraw",
		}
		if err := tx.Create(&transaction).Error; err != nil {
			return err
		}

		createdTx = transaction
		return nil
	})

	if err != nil {
		return nil, err
	}
	return &createdTx, nil
}
