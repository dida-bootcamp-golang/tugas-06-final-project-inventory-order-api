package dto

import (
	"time"

	"inventory-order-api/internal/entity"
)

type StockInRequest struct {
	Quantity int64  `json:"quantity" binding:"required,gt=0,lte=1000000"`
	Reason   string `json:"reason" binding:"max=500"`
}

// StockOutRequest needs a reason (damaged, lost, ...).
type StockOutRequest struct {
	Quantity int64  `json:"quantity" binding:"required,gt=0,lte=1000000"`
	Reason   string `json:"reason" binding:"required,notblank,max=500"`
}

// AdjustmentRequest: counted_stock is a pointer so that 0 ("everything is gone") is accepted.
type AdjustmentRequest struct {
	CountedStock *int64 `json:"counted_stock" binding:"required,gte=0,lte=2147483647"`
	Reason       string `json:"reason" binding:"required,notblank,max=500"`
}

type ProductRef struct {
	ID   int64  `json:"id"`
	SKU  string `json:"sku"`
	Name string `json:"name"`
}

type UserRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type MovementResponse struct {
	ID             int64      `json:"id"`
	Product        ProductRef `json:"product"`
	OrderID        *int64     `json:"order_id"`
	Type           string     `json:"type"`
	QuantityChange int64      `json:"quantity_change"`
	StockBefore    int64      `json:"stock_before"`
	StockAfter     int64      `json:"stock_after"`
	Reason         string     `json:"reason"`
	CreatedBy      UserRef    `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
}

func NewMovementResponse(m entity.StockMovement) MovementResponse {
	return MovementResponse{
		ID:             m.ID,
		Product:        ProductRef{ID: m.Product.ID, SKU: m.Product.SKU, Name: m.Product.Name},
		OrderID:        m.OrderID,
		Type:           m.Type,
		QuantityChange: m.QuantityChange,
		StockBefore:    m.StockBefore,
		StockAfter:     m.StockAfter,
		Reason:         m.Reason,
		CreatedBy:      UserRef{ID: m.CreatedBy.ID, Name: m.CreatedBy.Name},
		CreatedAt:      m.CreatedAt,
	}
}

func NewMovementResponses(items []entity.StockMovement) []MovementResponse {
	out := make([]MovementResponse, len(items))
	for i, m := range items {
		out[i] = NewMovementResponse(m)
	}
	return out
}
