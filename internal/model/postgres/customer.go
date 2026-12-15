package postgres

import "time"

type Customer struct {
	ID        int64 `gorm:"primaryKey"`
	Name      string
	Email     *string
	Phone     string
	Address   string
	IsActive  bool `gorm:"default:true"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Customer) TableName() string { return "customers" }
