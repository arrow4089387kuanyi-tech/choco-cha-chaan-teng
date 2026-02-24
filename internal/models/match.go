package models

import (
	"time"

	"github.com/google/uuid"
)

// MatchStatus 對局狀態
type MatchStatus string

const (
	StatusWaiting        MatchStatus = "waiting"      // 等待配對
	StatusActive         MatchStatus = "active"        // 進行中
	MatchStatusCompleted MatchStatus = "completed"     // 已完成
	StatusForcedEnded    MatchStatus = "forced_ended"  // 強制結束
)

// Match 對局記錄模型
type Match struct {
	MatchID   uuid.UUID     `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"match_id"`
	Status    MatchStatus   `gorm:"type:varchar(20);not null;default:'waiting'" json:"status"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
	Players   []MatchPlayer `gorm:"foreignKey:MatchID" json:"players,omitempty"`
}

// MatchPlayer 對局中的玩家記錄
type MatchPlayer struct {
	MatchID      uuid.UUID `gorm:"type:uuid;primaryKey" json:"match_id"`
	UserID       uint      `gorm:"primaryKey" json:"user_id"`
	StartBalance float64   `gorm:"type:numeric(20,2);not null" json:"start_balance"`
	EndBalance   float64   `gorm:"type:numeric(20,2);not null;default:0" json:"end_balance"`
	IsBankrupt   bool      `gorm:"not null;default:false" json:"is_bankrupt"`
}
