package entity

import (
	"errors"
	"math"
	"time"

	"inventory-order-api/common/query"
)

const (
	OrderConfirmed = "confirmed"
	OrderCompleted = "completed"
	OrderCancelled = "cancelled"
)

var OrderStatuses = []string{OrderConfirmed, OrderCompleted, OrderCancelled}

var ErrAmountOverflow = errors.New("order amount exceeds the supported maximum")

type OrderLineInput struct {
	ProductID int64
	Quantity  int64
}

type NewOrder struct {
	CustomerID int64
	CreatedBy  int64
	Notes      string
	Items      []OrderLineInput
}

// PricedLine is an order line with the price snapshot taken inside the order transaction.
type PricedLine struct {
	ProductID int64
	Quantity  int64
	UnitPrice int64
	Subtotal  int64
}

// PriceLines computes subtotals and the total in whole rupiah with overflow checks.
// prices must contain every product id of items.
func PriceLines(items []OrderLineInput, prices map[int64]int64) ([]PricedLine, int64, error) {
	lines := make([]PricedLine, len(items))
	var total int64
	for i, it := range items {
		price := prices[it.ProductID]
		if it.Quantity <= 0 || price < 0 {
			return nil, 0, ErrAmountOverflow
		}
		if price > math.MaxInt64/it.Quantity {
			return nil, 0, ErrAmountOverflow
		}
		sub := price * it.Quantity
		if total > math.MaxInt64-sub {
			return nil, 0, ErrAmountOverflow
		}
		total += sub
		lines[i] = PricedLine{ProductID: it.ProductID, Quantity: it.Quantity, UnitPrice: price, Subtotal: sub}
	}
	return lines, total, nil
}

// OrderProduct is the locked product state the order transaction decides on.
type OrderProduct struct {
	ID       int64
	Price    int64
	IsActive bool
}

type CustomerRef struct {
	ID   int64
	Name string
}

type OrderItemProduct struct {
	ID       int64
	SKU      string
	Name     string
	Category CategoryRef
}

type OrderItem struct {
	ID        int64
	Product   OrderItemProduct
	Quantity  int64
	UnitPrice int64
	Subtotal  int64
}

type OrderStatusChange struct {
	FromStatus *string
	ToStatus   string
	Reason     string
	ChangedBy  UserRef
	ChangedAt  time.Time
}

// Order: Items and StatusHistory are only filled for the detail view.
type Order struct {
	ID            int64
	OrderNumber   string
	Status        string
	TotalAmount   int64
	Notes         string
	OrderedAt     time.Time
	CompletedAt   *time.Time
	CancelledAt   *time.Time
	Customer      CustomerRef
	CreatedBy     UserRef
	Items         []OrderItem
	StatusHistory []OrderStatusChange
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type OrderFilter struct {
	Search     string
	Status     *string
	CustomerID *int64
	From       *time.Time
	To         *time.Time
	Sort       query.Sort
	Page       query.Page
}
