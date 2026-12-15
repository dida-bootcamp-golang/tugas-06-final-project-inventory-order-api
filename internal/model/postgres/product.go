package postgres

import "time"

type Product struct {
	ID          int64 `gorm:"primaryKey"`
	SKU         string
	Name        string
	Description string
	CategoryID  int64
	Price       int64
	Stock       int64
	IsActive    bool `gorm:"default:true"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Category    Category `gorm:"foreignKey:CategoryID"`
}

func (Product) TableName() string { return "products" }
