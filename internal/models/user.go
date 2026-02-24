package models

import (
	"time"
)

// User 玩家帳戶模型
type User struct {
	ID                uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Username          string    `gorm:"uniqueIndex;not null;size:100" json:"username"`
	ChipBalance       float64   `gorm:"type:numeric(20,2);not null;default:0;check:chip_balance >= 0" json:"chip_balance"`
	CommissionBalance float64   `gorm:"type:numeric(20,2);not null;default:0;check:commission_balance >= 0" json:"commission_balance"`
	BoundTronAddress  string    `gorm:"index;size:255" json:"bound_tron_address"`  // 玩家綁定的 TRC-20 錢包地址
	DepositAddress    string    `gorm:"uniqueIndex;size:255" json:"deposit_address"` // 系統為該玩家衍生分配的專屬入金地址
	DepositPrivateKey string    `gorm:"size:255" json:"-"`                           // 向後相容（新用戶不再寫入）
	DepositKeyIndex   uint      `gorm:"not null;default:0" json:"-"`                 // HD 派生序號（Seed + Index → 地址）
	ReferrerID        *uint     `gorm:"index" json:"referrer_id"`                    // 推薦人 ID
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}
