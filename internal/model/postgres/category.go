// Package postgres contains GORM persistence models. They mirror the SQL migrations and are
// only used inside internal/repository/postgres. Schema changes go through migrations, not AutoMigrate.
package postgres

import "time"

type Category struct {
	ID          int64 `gorm:"primaryKey"`
	Name        string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (Category) TableName() string { return "categories" }
