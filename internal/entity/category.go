package entity

import (
	"time"

	"inventory-order-api/common/query"
)

type Category struct {
	ID          int64
	Name        string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type CategoryFilter struct {
	Search string
	Sort   query.Sort
	Page   query.Page
}
