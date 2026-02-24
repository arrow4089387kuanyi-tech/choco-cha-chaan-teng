package api

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"

	"mahjong/internal/models"
	"mahjong/internal/services"
	"mahjong/pkg/db"

	"github.com/gin-gonic/gin"
)

// GetUserMe 回傳當前使用者的完整資料（餘額、入金地址、推薦數、佣金等）
// 若使用者尚未註冊，自動建立帳號並生成專屬入金地址
func GetUserMe(c *gin.Context) {
	userIDStr := c.Query("user_id")
	if userIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing user_id"})
		return
	}

	postgresDB := db.GetDB()
	username := "tg" + userIDStr

	var user models.User
	result := postgresDB.Where("username = ?", username).First(&user)

	// ====== 自動註冊：用戶不存在則立即建立 ======
	if result.Error != nil {
		user = models.User{
			Username: username,
		}

		// 嘗試從 query 參數讀取推薦人
		refStr := c.Query("ref")
		if refStr != "" {
			if refID, err := strconv.ParseUint(refStr, 10, 64); err == nil {
				uid := uint(refID)
				user.ReferrerID = &uid
			}
		}

		if err := postgresDB.Create(&user).Error; err != nil {
			log.Printf("[API] 自動建立用戶 %s 失敗: %v", username, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "建立用戶失敗"})
			return
		}
		log.Printf("[API] 自動建立用戶 %s (ID=%d)", username, user.ID)
	}

	// ====== 生成專屬入金地址 ======
	if user.DepositAddress == "" {
		seedHex := os.Getenv("TRON_MASTER_SEED")

		if seedHex != "" {
			// 使用 HD 派生（Seed + UserID → 地址）
			addr, _, err := services.DeriveKeypairFromSeed(user.ID)
			if err != nil {
				log.Printf("[API] 為用戶 %s HD 派生地址失敗: %v", username, err)
			} else {
				user.DepositAddress = addr
				user.DepositKeyIndex = user.ID // 用 UserID 作為派生序號
				postgresDB.Save(&user)
				log.Printf("[API] 為用戶 %s 派生入金地址: %s (index=%d)", username, addr, user.ID)
			}
		} else {
			// 沒有 Seed 時退回隨機生成（向後相容）
			newAddr, newPriv, err := services.GenerateTronKeypair()
			if err != nil {
				log.Printf("[API] 為用戶 %s 生成入金地址失敗: %v", username, err)
			} else if newAddr != "" {
				user.DepositAddress = newAddr
				user.DepositPrivateKey = newPriv
				postgresDB.Save(&user)
				log.Printf("[API] 為用戶 %s 隨機生成入金地址: %s", username, newAddr)
			}
		}
	}

	// 計算已邀請人數
	var referredCount int64
	postgresDB.Model(&models.User{}).Where("referrer_id = ?", user.ID).Count(&referredCount)

	c.JSON(http.StatusOK, gin.H{
		"uid":                strconv.FormatUint(uint64(user.ID), 10),
		"username":           user.Username,
		"chip_balance":       fmt.Sprintf("%.2f", user.ChipBalance),
		"commission_balance": fmt.Sprintf("%.2f", user.CommissionBalance),
		"deposit_address":    user.DepositAddress,
		"bound_address":      user.BoundTronAddress,
		"referred_count":     referredCount,
	})
}
