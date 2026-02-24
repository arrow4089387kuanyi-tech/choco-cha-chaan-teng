package models

import "time"

// AccountType 系統金庫帳戶類型
type AccountType string

const (
	AccountWithdrawalFee AccountType = "withdrawal_fee_2usdt" // 提現手續費帳戶
	AccountGameRake      AccountType = "game_rake_pool"       // 遊戲抽水帳戶
)

// SystemTreasury 系統金庫模型
type SystemTreasury struct {
	AccountType  AccountType `gorm:"type:varchar(50);primaryKey" json:"account_type"`
	TotalBalance float64     `gorm:"type:numeric(20,2);not null;default:0" json:"total_balance"`
	UpdatedAt    time.Time   `json:"updated_at"`
}
