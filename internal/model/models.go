package model

import (
	"encoding/json"
	"gorm.io/gorm"
	"time"
)

type User struct {
	ID           uint64     `json:"id" gorm:"primaryKey"`
	Email        string     `json:"email" gorm:"size:254;uniqueIndex;not null"`
	DisplayName  string     `json:"display_name" gorm:"size:80;not null"`
	PasswordHash string     `json:"-" gorm:"size:100;not null"`
	Role         string     `json:"role" gorm:"size:10;not null"`
	DisabledAt   *time.Time `json:"disabled_at"`
	Avatar       string     `json:"avatar" gorm:"size:512"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}
type RefreshToken struct {
	ID        uint64     `json:"id" gorm:"primaryKey"`
	UserID    uint64     `json:"user_id" gorm:"index;not null"`
	TokenHash string     `json:"-" gorm:"size:64;uniqueIndex;not null"`
	ExpiresAt time.Time  `json:"expires_at" gorm:"index;not null"`
	RevokedAt *time.Time `json:"revoked_at"`
	CreatedAt time.Time  `json:"created_at"`
}
type Ledger struct {
	ID           uint64          `json:"id" gorm:"primaryKey"`
	Name         string          `json:"name" gorm:"size:80;not null"`
	BaseCurrency string          `json:"base_currency" gorm:"size:3;default:CNY;not null"`
	InviteCode   string          `json:"invite_code" gorm:"size:6;uniqueIndex;not null"`
	Settings     json.RawMessage `json:"settings" gorm:"type:json"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}
type Member struct {
	ID       uint64    `json:"id" gorm:"primaryKey"`
	LedgerID uint64    `json:"ledger_id" gorm:"uniqueIndex:uq_members;not null"`
	UserID   uint64    `json:"user_id" gorm:"uniqueIndex:uq_members;index;not null"`
	Role     string    `json:"role" gorm:"size:10;not null"`
	JoinedAt time.Time `json:"joined_at" gorm:"autoCreateTime"`
}
type Category struct {
	ID        uint64         `json:"id" gorm:"primaryKey"`
	LedgerID  uint64         `json:"ledger_id" gorm:"index;not null"`
	Name      string         `json:"name" gorm:"size:40;not null"`
	Kind      string         `json:"kind" gorm:"size:10;not null"`
	Icon      string         `json:"icon" gorm:"size:40"`
	Color     string         `json:"color" gorm:"size:7"`
	Sort      int            `json:"sort"`
	DeletedAt gorm.DeletedAt `json:"deleted_at" gorm:"index"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}
type Account struct {
	ID                 uint64          `json:"id" gorm:"primaryKey"`
	LedgerID           uint64          `json:"ledger_id" gorm:"index;not null"`
	Name               string          `json:"name" gorm:"size:80;not null"`
	Type               string          `json:"type" gorm:"size:30"`
	ProviderCode       string          `json:"provider_code" gorm:"size:80"`
	ProviderMeta       json.RawMessage `json:"provider_meta" gorm:"type:json"`
	CredentialRef      string          `json:"-" gorm:"size:255"`
	ManualBalanceMinor int64           `json:"manual_balance_minor"`
	SyncedBalanceMinor *int64          `json:"synced_balance_minor"`
	BalanceSource      string          `json:"balance_source" gorm:"size:20;default:MANUAL"`
	LastSyncedAt       *time.Time      `json:"last_synced_at"`
	Sort               int             `json:"sort"`
	DeletedAt          gorm.DeletedAt  `json:"deleted_at" gorm:"index"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}
type Entry struct {
	ID              uint64          `json:"id" gorm:"primaryKey"`
	LedgerID        uint64          `json:"ledger_id" gorm:"index:idx_entry_day,priority:1;index:idx_entry_sync,priority:1;not null"`
	Type            string          `json:"type" gorm:"size:10;not null"`
	Currency        string          `json:"currency" gorm:"size:3;not null"`
	AmountMinor     int64           `json:"amount_minor" gorm:"not null"`
	FxRateMicros    int64           `json:"fx_rate_micros" gorm:"default:1000000;not null"`
	AmountBaseMinor int64           `json:"amount_base_minor" gorm:"not null"`
	Day             string          `json:"day" gorm:"type:varchar(10);index:idx_entry_day,priority:2;not null"`
	OccurredAt      time.Time       `json:"occurred_at" gorm:"type:datetime(6);index:idx_entry_day,priority:3;not null"`
	CreatedByUserID uint64          `json:"created_by_user_id" gorm:"not null"`
	PaidByUserID    uint64          `json:"paid_by_user_id" gorm:"not null"`
	CategoryID      *uint64         `json:"category_id"`
	AccountID       *uint64         `json:"account_id"`
	Note            string          `json:"note" gorm:"size:1000"`
	Meta            json.RawMessage `json:"meta" gorm:"type:json"`
	Version         uint64          `json:"version" gorm:"default:1;not null"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at" gorm:"type:datetime(6);index:idx_entry_sync,priority:2"`
	DeletedAt       gorm.DeletedAt  `json:"deleted_at" gorm:"index"`
}
type Attachment struct {
	ID              uint64         `json:"id" gorm:"primaryKey"`
	LedgerID        uint64         `json:"ledger_id" gorm:"index;not null"`
	EntryID         uint64         `json:"entry_id" gorm:"index;not null"`
	RelativePath    string         `json:"relative_path" gorm:"size:512"`
	FileName        string         `json:"file_name" gorm:"size:255"`
	Mime            string         `json:"mime" gorm:"size:100"`
	SizeBytes       int64          `json:"size_bytes"`
	SHA256          string         `json:"sha256" gorm:"size:64"`
	CreatedByUserID uint64         `json:"created_by_user_id"`
	CreatedAt       time.Time      `json:"created_at"`
	DeletedAt       gorm.DeletedAt `json:"deleted_at" gorm:"index"`
}
type SystemSetting struct {
	Key   string `json:"key" gorm:"primaryKey;size:100"`
	Value string `json:"value" gorm:"type:text;not null"`
}

// Persisted, row-locked login throttling survives app restarts.
type LoginAttempt struct {
	Email       string `gorm:"primaryKey;size:254"`
	Failures    int
	LockedUntil *time.Time
	UpdatedAt   time.Time
}
