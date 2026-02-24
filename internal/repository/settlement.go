package repository

import (
	"time"

	"mahjong/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ProcessSettlement 將 Redis 中的最終結算結果寫入 PostgreSQL
// 使用行級鎖（SELECT ... FOR UPDATE）防止並發寫入時的競態條件
func ProcessSettlement(db *gorm.DB, matchID string, finalBalances map[string]float64, platformRake float64, referralMap map[string]float64) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for userIDStr, endBal := range finalBalances {
			var user models.User
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("username = ?", userIDStr).First(&user).Error; err != nil {
				continue
			}

			diff := endBal - user.ChipBalance
			user.ChipBalance = endBal
			if err := tx.Save(&user).Error; err != nil {
				return err
			}

			actionType := models.TxGameWin
			if diff < 0 {
				actionType = models.TxGameBet
			}
			tx.Create(&models.Transaction{
				UserID:      user.ID,
				Amount:      diff,
				Type:        actionType,
				ReferenceID: matchID,
			})
		}

		// 更新系統金庫（抽水收入）
		if platformRake > 0 {
			var treasury models.SystemTreasury
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&treasury, "account_type = ?", models.AccountGameRake).Error; err == nil {
				treasury.TotalBalance += platformRake
				treasury.UpdatedAt = time.Now()
				tx.Save(&treasury)

				tx.Create(&models.Transaction{
					UserID:      0,
					Amount:      platformRake,
					Type:        models.TxRakeFee,
					ReferenceID: matchID,
				})
			}
		}

		// 處理推薦人佣金
		for referrerIDStr, refBounty := range referralMap {
			if refBounty <= 0 {
				continue
			}
			var refUser models.User
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", referrerIDStr).First(&refUser).Error; err == nil {
				refUser.CommissionBalance += refBounty
				tx.Save(&refUser)

				tx.Create(&models.Transaction{
					UserID:      refUser.ID,
					Amount:      refBounty,
					Type:        models.TxRakeFee,
					ReferenceID: "commission:" + matchID,
				})
			}
		}

		// 更新對局狀態
		tx.Model(&models.Match{}).Where("match_id = ?", matchID).Update("status", models.MatchStatusCompleted)

		return nil
	})
}
