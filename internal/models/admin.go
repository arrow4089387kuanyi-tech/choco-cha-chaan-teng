package models

import (
	"time"
)

// AdminLog 管理員操作日誌
type AdminLog struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	AdminUser string    `gorm:"size:50;not null;index" json:"admin_user"`
	Action    string    `gorm:"size:100;not null" json:"action"`           // 操作類型，如 ApproveWithdrawal
	TargetID  string    `gorm:"size:255;index" json:"target_id,omitempty"` // 操作目標 ID
	Details   string    `gorm:"type:text" json:"details,omitempty"`        // 操作詳情
	IPAddress string    `gorm:"size:45" json:"ip_address,omitempty"`       // 操作者 IP
	Timestamp time.Time `gorm:"autoCreateTime;index" json:"timestamp"`
}
