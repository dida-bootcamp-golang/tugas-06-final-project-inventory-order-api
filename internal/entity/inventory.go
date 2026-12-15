package entity

import (
	"time"

	"inventory-order-api/common/query"
)

// Stock movement types (stock_movements.type CHECK constraint).
const (
	MovementStockIn    = "stock_in"
	MovementStockOut   = "stock_out"
	MovementAdjustment = "adjustment"
	MovementSale       = "sale"
	MovementSaleCancel = "sale_cancel"
)

var MovementTypes = []string{MovementStockIn, MovementStockOut, MovementAdjustment, MovementSale, MovementSaleCancel}

type UserRef struct {
	ID   int64
	Name string
}

type ProductRef struct {
	ID   int64
	SKU  string
	Name string
}

// StockMovement is one ledger row. QuantityChange is signed: + adds stock, - removes it.
type StockMovement struct {
	ID             int64
	Product        ProductRef
	OrderID        *int64
	Type           string
	QuantityChange int64
	StockBefore    int64
	StockAfter     int64
	Reason         string
	CreatedBy      UserRef
	CreatedAt      time.Time
}

// NewStockMovement is what a stock change writes into the ledger.
type NewStockMovement struct {
	ProductID      int64
	OrderID        *int64
	Type           string
	QuantityChange int64
	StockBefore    int64
	StockAfter     int64
	Reason         string
	CreatedBy      int64
}

type StockMovementFilter struct {
	ProductID *int64
	Type      *string
	From      *time.Time // inclusive
	To        *time.Time // exclusive
	Sort      query.Sort
	Page      query.Page
}
