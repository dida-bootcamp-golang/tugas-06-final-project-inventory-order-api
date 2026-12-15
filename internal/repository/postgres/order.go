package postgres

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"inventory-order-api/internal/entity"
	model "inventory-order-api/internal/model/postgres"
)

// OrderRepository: every write method is meant to run inside TxManager.WithinTx.
type OrderRepository struct{ db *gorm.DB }

func NewOrderRepository(db *gorm.DB) *OrderRepository { return &OrderRepository{db: db} }

// CustomerIsActive reads the customer FOR SHARE: it cannot be deactivated or deleted until the order commits.
func (r *OrderRepository) CustomerIsActive(ctx context.Context, id int64) (bool, error) {
	var row struct{ IsActive bool }
	res := conn(ctx, r.db).Raw(`SELECT is_active FROM customers WHERE id = ? FOR SHARE`, id).Scan(&row)
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected == 0 {
		return false, entity.ErrNotFound
	}
	return row.IsActive, nil
}

// LockProducts locks the ordered products in id order. Price, active flag and stock are then fixed
// for this transaction, and the same lock order in every order prevents deadlocks.
func (r *OrderRepository) LockProducts(ctx context.Context, ids []int64) ([]entity.OrderProduct, error) {
	var rows []entity.OrderProduct
	err := conn(ctx, r.db).Raw(`SELECT id, price, is_active FROM products WHERE id IN ? ORDER BY id FOR UPDATE`, ids).Scan(&rows).Error
	return rows, err
}

func (r *OrderRepository) InsertOrder(ctx context.Context, customerID, createdBy int64, notes string, total int64) (int64, error) {
	var id int64
	err := conn(ctx, r.db).Raw(`INSERT INTO orders (customer_id, created_by, total_amount, notes)
		VALUES (?, ?, ?, ?) RETURNING id`, customerID, createdBy, total, notes).Scan(&id).Error
	return id, mapError(err, false)
}

func (r *OrderRepository) InsertItems(ctx context.Context, orderID int64, lines []entity.PricedLine) error {
	items := make([]model.OrderItem, len(lines))
	for i, l := range lines {
		items[i] = model.OrderItem{OrderID: orderID, ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Subtotal: l.Subtotal}
	}
	return mapError(conn(ctx, r.db).Omit(clause.Associations).Create(&items).Error, false)
}

func (r *OrderRepository) InsertHistory(ctx context.Context, orderID int64, from *string, to, reason string, changedBy int64) error {
	return mapError(conn(ctx, r.db).Exec(`INSERT INTO order_status_histories (order_id, from_status, to_status, reason, changed_by)
		VALUES (?, ?, ?, ?, ?)`, orderID, from, to, reason, changedBy).Error, false)
}

// Transition statements only match a confirmed order, so two concurrent transitions cannot both win:
// the second one waits for the row lock and then finds status <> 'confirmed'.
const (
	completeOrderSQL = `UPDATE orders SET status = 'completed', completed_at = now(), updated_at = now()
		WHERE id = ? AND status = 'confirmed'`
	cancelOrderSQL = `UPDATE orders SET status = 'cancelled', cancelled_at = now(), updated_at = now()
		WHERE id = ? AND status = 'confirmed'`
)

func (r *OrderRepository) Complete(ctx context.Context, id int64) error {
	return r.transition(ctx, completeOrderSQL, id)
}

func (r *OrderRepository) Cancel(ctx context.Context, id int64) error {
	return r.transition(ctx, cancelOrderSQL, id)
}

func (r *OrderRepository) transition(ctx context.Context, sql string, id int64) error {
	res := conn(ctx, r.db).Exec(sql, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 1 {
		return nil
	}
	var exists bool
	if err := conn(ctx, r.db).Raw(`SELECT EXISTS (SELECT 1 FROM orders WHERE id = ?)`, id).Scan(&exists).Error; err != nil {
		return err
	}
	if !exists {
		return entity.ErrNotFound
	}
	return entity.ErrStateConflict
}

// Lines returns the order lines in product id order (the same lock order as order creation).
func (r *OrderRepository) Lines(ctx context.Context, orderID int64) ([]entity.PricedLine, error) {
	var rows []entity.PricedLine
	err := conn(ctx, r.db).Raw(`SELECT product_id, quantity, unit_price, subtotal FROM order_items
		WHERE order_id = ? ORDER BY product_id`, orderID).Scan(&rows).Error
	return rows, err
}

// Nested associations only select what the response shows: users never load password_hash.
func onlyIDName(db *gorm.DB) *gorm.DB { return db.Select("id", "name") }

// GetDetail loads the order with Preload: one query per association level (no N+1, no row explosion).
func (r *OrderRepository) GetDetail(ctx context.Context, id int64) (entity.Order, error) {
	var m model.Order
	err := conn(ctx, r.db).
		Preload("Customer", onlyIDName).
		Preload("CreatedBy", onlyIDName).
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
		Preload("Items.Product", func(db *gorm.DB) *gorm.DB { return db.Select("id", "sku", "name", "category_id") }).
		Preload("Items.Product.Category", onlyIDName).
		Preload("StatusHistories", func(db *gorm.DB) *gorm.DB { return db.Order("changed_at, id") }).
		Preload("StatusHistories.ChangedBy", onlyIDName).
		First(&m, id).Error
	if err != nil {
		return entity.Order{}, mapError(err, false)
	}
	return toOrderEntity(m), nil
}

type orderRow struct {
	ID           int64
	OrderNumber  string
	Status       string
	TotalAmount  int64
	Notes        string
	OrderedAt    time.Time
	CompletedAt  *time.Time
	CancelledAt  *time.Time
	CustomerID   int64
	CustomerName string
	CreatedBy    int64
	CreatorName  string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// List uses JOINs (one row per order, needed for searching by customer name).
func (r *OrderRepository) List(ctx context.Context, f entity.OrderFilter) ([]entity.Order, int64, error) {
	filtered := func() *gorm.DB {
		q := conn(ctx, r.db).Table("orders AS o").
			Joins("JOIN customers c ON c.id = o.customer_id").
			Joins("JOIN users u ON u.id = o.created_by")
		if f.Search != "" {
			p := likePattern(f.Search)
			q = q.Where("(o.order_number ILIKE ? OR c.name ILIKE ?)", p, p)
		}
		if f.Status != nil {
			q = q.Where("o.status = ?", *f.Status)
		}
		if f.CustomerID != nil {
			q = q.Where("o.customer_id = ?", *f.CustomerID)
		}
		if f.From != nil {
			q = q.Where("o.ordered_at >= ?", *f.From)
		}
		if f.To != nil {
			q = q.Where("o.ordered_at < ?", *f.To)
		}
		return q
	}
	var total int64
	if err := filtered().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []entity.Order{}, 0, nil
	}
	var rows []orderRow
	err := filtered().Select(`o.id, o.order_number, o.status, o.total_amount, o.notes, o.ordered_at, o.completed_at,
		o.cancelled_at, o.customer_id, c.name AS customer_name, o.created_by, u.name AS creator_name, o.created_at, o.updated_at`).
		Clauses(orderBy(f.Sort)).Limit(f.Page.Limit).Offset(f.Page.Offset()).Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]entity.Order, len(rows))
	for i, row := range rows {
		out[i] = entity.Order{
			ID: row.ID, OrderNumber: row.OrderNumber, Status: row.Status, TotalAmount: row.TotalAmount, Notes: row.Notes,
			OrderedAt: row.OrderedAt, CompletedAt: row.CompletedAt, CancelledAt: row.CancelledAt,
			Customer:  entity.CustomerRef{ID: row.CustomerID, Name: row.CustomerName},
			CreatedBy: entity.UserRef{ID: row.CreatedBy, Name: row.CreatorName},
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
	}
	return out, total, nil
}

func toOrderEntity(m model.Order) entity.Order {
	o := entity.Order{
		ID: m.ID, OrderNumber: m.OrderNumber, Status: m.Status, TotalAmount: m.TotalAmount, Notes: m.Notes,
		OrderedAt: m.OrderedAt, CompletedAt: m.CompletedAt, CancelledAt: m.CancelledAt,
		Customer:      entity.CustomerRef{ID: m.Customer.ID, Name: m.Customer.Name},
		CreatedBy:     entity.UserRef{ID: m.CreatedBy.ID, Name: m.CreatedBy.Name},
		Items:         make([]entity.OrderItem, len(m.Items)),
		StatusHistory: make([]entity.OrderStatusChange, len(m.StatusHistories)),
		CreatedAt:     m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
	for i, it := range m.Items {
		o.Items[i] = entity.OrderItem{
			ID: it.ID, Quantity: it.Quantity, UnitPrice: it.UnitPrice, Subtotal: it.Subtotal,
			Product: entity.OrderItemProduct{
				ID: it.Product.ID, SKU: it.Product.SKU, Name: it.Product.Name,
				Category: entity.CategoryRef{ID: it.Product.Category.ID, Name: it.Product.Category.Name},
			},
		}
	}
	for i, h := range m.StatusHistories {
		o.StatusHistory[i] = entity.OrderStatusChange{
			FromStatus: h.FromStatus, ToStatus: h.ToStatus, Reason: h.Reason,
			ChangedBy: entity.UserRef{ID: h.ChangedBy.ID, Name: h.ChangedBy.Name}, ChangedAt: h.ChangedAt,
		}
	}
	return o
}
