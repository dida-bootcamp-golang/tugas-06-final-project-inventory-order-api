package postgres

import "time"

// User mirrors migrations/00001_identity_access.sql. The default tags matter: without them
// GORM inserts Go zero values (is_active=false, security_version=0) instead of the column defaults.
type User struct {
	ID              int64 `gorm:"primaryKey"`
	Name            string
	Email           string
	PasswordHash    string
	IsActive        bool  `gorm:"default:true"`
	SecurityVersion int64 `gorm:"default:1"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (User) TableName() string { return "users" }
