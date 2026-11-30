package domain

import (
	"time"

	"github.com/google/uuid"
)

// PushSubscription: 1 trinh duyet / thiet bi da cho phep nhan Web Push.
// Endpoint + P256dh + Auth lay nguyen tu PushSubscription.toJSON() cua trinh duyet.
type PushSubscription struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	UserID    uuid.UUID  `gorm:"type:uuid;not null;index:ix_push_subscriptions_user,priority:1" json:"user_id"`
	Endpoint  string     `gorm:"type:text;not null;uniqueIndex:ux_push_subscriptions_endpoint" json:"endpoint"`
	P256dh    string     `gorm:"size:128;not null" json:"-"`
	Auth      string     `gorm:"size:64;not null" json:"-"`
	UserAgent string     `gorm:"size:512;not null;default:''" json:"user_agent"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`

	// FailureCount: so lan gui loi lien tiep (thanh cong -> 0). Push service tra
	// 404/410 thi xoa luon, khong doi toi nguong.
	FailureCount  int        `gorm:"not null;default:0" json:"failure_count"`
	LastError     string     `gorm:"size:512;not null;default:''" json:"last_error,omitempty"`
	LastSuccessAt *time.Time `json:"last_success_at,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `gorm:"index:ix_push_subscriptions_user,priority:2,sort:desc" json:"updated_at"`
}

func (PushSubscription) TableName() string { return "push_subscriptions" }
