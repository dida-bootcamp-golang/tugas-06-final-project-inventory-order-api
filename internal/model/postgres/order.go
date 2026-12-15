package postgres

import "time"

// Order and its children are read with Preload for the nested detail response.
type Order struct {
	ID              int64 `gorm:"primaryKey"`
	OrderNumber     string
	CustomerID      int64
	CreatedByID     int64 `gorm:"column:created_by"`
	Status          string
	TotalAmount     int64
	Notes           string
	OrderedAt       time.Time
	CompletedAt     *time.Time
	CancelledAt     *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Customer        Customer             `gorm:"foreignKey:CustomerID"`
	CreatedBy       User                 `gorm:"foreignKey:CreatedByID"`
	Items           []OrderItem          `gorm:"foreignKey:OrderID"`
	StatusHistories []OrderStatusHistory `gorm:"foreignKey:OrderID"`
}

func (Order) TableName() string { return "orders" }

type OrderItem struct {
	ID        int64 `gorm:"primaryKey"`
	OrderID   int64
	ProductID int64
	Quantity  int64
	UnitPrice int64
	Subtotal  int64
	Product   Product `gorm:"foreignKey:ProductID"`
}

func (OrderItem) TableName() string { return "order_items" }

type OrderStatusHistory struct {
	ID          int64 `gorm:"primaryKey"`
	OrderID     int64
	FromStatus  *string
	ToStatus    string
	Reason      string
	ChangedByID int64 `gorm:"column:changed_by"`
	ChangedAt   time.Time
	ChangedBy   User `gorm:"foreignKey:ChangedByID"`
}

func (OrderStatusHistory) TableName() string { return "order_status_histories" }
