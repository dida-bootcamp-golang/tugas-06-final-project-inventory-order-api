package dto

import (
	"time"

	"inventory-order-api/internal/entity"
)

// CreateOrderRequest has no price or total: prices are read (and locked) from the database.
// Unknown fields such as "unit_price" are rejected with 400.
type CreateOrderRequest struct {
	CustomerID int64              `json:"customer_id" binding:"required,gt=0"`
	Notes      string             `json:"notes" binding:"max=1000"`
	Items      []OrderItemRequest `json:"items" binding:"required,min=1,max=50,unique=ProductID,dive"`
}

type OrderItemRequest struct {
	ProductID int64 `json:"product_id" binding:"required,gt=0"`
	Quantity  int64 `json:"quantity" binding:"required,gt=0,lte=1000"`
}

func (r CreateOrderRequest) ToNewOrder(createdBy int64) entity.NewOrder {
	items := make([]entity.OrderLineInput, len(r.Items))
	for i, it := range r.Items {
		items[i] = entity.OrderLineInput{ProductID: it.ProductID, Quantity: it.Quantity}
	}
	return entity.NewOrder{CustomerID: r.CustomerID, CreatedBy: createdBy, Notes: r.Notes, Items: items}
}

type CancelOrderRequest struct {
	Reason string `json:"reason" binding:"required,notblank,max=500"`
}

type Ref struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ItemProduct struct {
	ID       int64  `json:"id"`
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	Category Ref    `json:"category"`
}

type OrderItemResponse struct {
	ID        int64       `json:"id"`
	Quantity  int64       `json:"quantity"`
	UnitPrice int64       `json:"unit_price"`
	Subtotal  int64       `json:"subtotal"`
	Product   ItemProduct `json:"product"`
}

type StatusHistoryResponse struct {
	FromStatus *string   `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	Reason     string    `json:"reason"`
	ChangedBy  Ref       `json:"changed_by"`
	ChangedAt  time.Time `json:"changed_at"`
}

// OrderSummary is one row of the list.
type OrderSummary struct {
	ID          int64      `json:"id"`
	OrderNumber string     `json:"order_number"`
	Status      string     `json:"status"`
	TotalAmount int64      `json:"total_amount"`
	Notes       string     `json:"notes"`
	OrderedAt   time.Time  `json:"ordered_at"`
	CompletedAt *time.Time `json:"completed_at"`
	CancelledAt *time.Time `json:"cancelled_at"`
	Customer    Ref        `json:"customer"`
	CreatedBy   Ref        `json:"created_by"`
}

type OrderDetail struct {
	OrderSummary
	Items         []OrderItemResponse     `json:"items"`
	StatusHistory []StatusHistoryResponse `json:"status_history"`
}

func NewOrderSummary(o entity.Order) OrderSummary {
	return OrderSummary{
		ID: o.ID, OrderNumber: o.OrderNumber, Status: o.Status, TotalAmount: o.TotalAmount, Notes: o.Notes,
		OrderedAt: o.OrderedAt, CompletedAt: o.CompletedAt, CancelledAt: o.CancelledAt,
		Customer:  Ref{ID: o.Customer.ID, Name: o.Customer.Name},
		CreatedBy: Ref{ID: o.CreatedBy.ID, Name: o.CreatedBy.Name},
	}
}

func NewOrderSummaries(items []entity.Order) []OrderSummary {
	out := make([]OrderSummary, len(items))
	for i, o := range items {
		out[i] = NewOrderSummary(o)
	}
	return out
}

func NewOrderDetail(o entity.Order) OrderDetail {
	d := OrderDetail{
		OrderSummary:  NewOrderSummary(o),
		Items:         make([]OrderItemResponse, len(o.Items)),
		StatusHistory: make([]StatusHistoryResponse, len(o.StatusHistory)),
	}
	for i, it := range o.Items {
		d.Items[i] = OrderItemResponse{
			ID: it.ID, Quantity: it.Quantity, UnitPrice: it.UnitPrice, Subtotal: it.Subtotal,
			Product: ItemProduct{
				ID: it.Product.ID, SKU: it.Product.SKU, Name: it.Product.Name,
				Category: Ref{ID: it.Product.Category.ID, Name: it.Product.Category.Name},
			},
		}
	}
	for i, h := range o.StatusHistory {
		d.StatusHistory[i] = StatusHistoryResponse{
			FromStatus: h.FromStatus, ToStatus: h.ToStatus, Reason: h.Reason,
			ChangedBy: Ref{ID: h.ChangedBy.ID, Name: h.ChangedBy.Name}, ChangedAt: h.ChangedAt,
		}
	}
	return d
}
