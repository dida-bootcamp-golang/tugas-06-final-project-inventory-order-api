package entity

import (
	"time"

	"inventory-order-api/common/query"
)

// Customer.Email is nil when the customer has no email (stored as NULL, so the partial unique index ignores it).
type Customer struct {
	ID        int64
	Name      string
	Email     *string
	Phone     string
	Address   string
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type CustomerFilter struct {
	Search   string
	IsActive *bool
	Sort     query.Sort
	Page     query.Page
}

// CustomerWrite: IsActive nil means true on create and unchanged on update.
type CustomerWrite struct {
	Name     string
	Email    *string
	Phone    string
	Address  string
	IsActive *bool
}
