package entity

import (
	"time"

	"inventory-order-api/common/query"
)

// CategoryRef is the nested category inside a product (id + name, no timestamps).
type CategoryRef struct {
	ID   int64
	Name string
}

// Product prices are whole rupiah. Stock is read-only here: only inventory and order flows change it.
type Product struct {
	ID          int64
	SKU         string
	Name        string
	Description string
	Category    CategoryRef
	Price       int64
	Stock       int64
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ProductFilter: nil pointer means "filter not given".
type ProductFilter struct {
	Search     string
	CategoryID *int64
	IsActive   *bool
	MinPrice   *int64
	MaxPrice   *int64
	InStock    *bool
	Sort       query.Sort
	Page       query.Page
}

// ProductWrite is what create/update may change. There is no stock field on purpose.
// IsActive nil means: true on create, unchanged on update.
type ProductWrite struct {
	SKU         string
	Name        string
	Description string
	CategoryID  int64
	Price       int64
	IsActive    *bool
}
