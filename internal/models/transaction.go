package models

import (
	"time"

	"github.com/google/uuid"
)

// TxType 交易類型
type TxType string

// TxStatus 交易狀態
type TxStatus string

const (
	TxDeposit  TxType = "deposit"  // 入金
	TxWithdraw TxType = "withdraw" // 提現
	TxGameBet  TxType = "game_bet" // 下注（扣款）
	TxGameWin  TxType = "game_win" // 贏牌（入帳）
	TxRakeFee  TxType = "rake_fee" // 抽水 / 佣金

	TxStatusCompleted  TxStatus = "completed"      // 已完成
	StatusPendingReview TxStatus = "pending_review" // 待人工審核
	StatusRejected     TxStatus = "rejected"        // 已拒絕
)

// Transaction 交易記錄模型
type Transaction struct {
	TxID        uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"tx_id"`
	UserID      uint      `gorm:"not null;index" json:"user_id"`
	Amount      float64   `gorm:"type:numeric(20,2);not null" json:"amount"` // 負值代表扣款
	Type        TxType    `gorm:"type:varchar(50);not null" json:"type"`
	Status      TxStatus  `gorm:"type:varchar(20);not null;default:'completed';index" json:"status"`
	ReferenceID string    `gorm:"size:255;index" json:"reference_id"` // 關聯 ID（對局 ID 或鏈上交易哈希）
	Timestamp   time.Time `gorm:"autoCreateTime;index" json:"timestamp"`
}

// TransactionLog 鏈上交易日誌模型（用於防範雙重入帳 Double Spending）
type TransactionLog struct {
	TxID      string    `gorm:"type:varchar(255);primaryKey" json:"tx_id"` // TronGrid transaction_id
	UserID    uint      `gorm:"index" json:"user_id"`
	Amount    float64   `gorm:"type:numeric(20,2)" json:"amount"`
	Status    TxStatus  `gorm:"type:varchar(20);default:'completed'" json:"status"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"created_at"`
}
