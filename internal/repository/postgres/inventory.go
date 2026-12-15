package postgres

import (
	"context"
	"time"

	"gorm.io/gorm"

	"inventory-order-api/internal/entity"
)

// InventoryRepository holds the stock primitives shared by the inventory and sales order features.
// Every method must run inside a transaction together with the matching ledger insert.
type InventoryRepository struct{ db *gorm.DB }

func NewInventoryRepository(db *gorm.DB) *InventoryRepository { return &InventoryRepository{db: db} }

// ChangeStock applies delta atomically and only if the result stays >= 0. The condition is checked by
// the UPDATE itself while it holds the row lock, so concurrent callers can never oversell.
func (r *InventoryRepository) ChangeStock(ctx context.Context, productID, delta int64) (before, after int64, err error) {
	var row struct{ Stock int64 }
	res := conn(ctx, r.db).Raw(`UPDATE products SET stock = stock + ?, updated_at = now()
		WHERE id = ? AND stock + ? >= 0 RETURNING stock`, delta, productID, delta).Scan(&row)
	if res.Error != nil {
		return 0, 0, mapError(res.Error, false)
	}
	if res.RowsAffected == 0 {
		var exists bool
		if err := conn(ctx, r.db).Raw(`SELECT EXISTS (SELECT 1 FROM products WHERE id = ?)`, productID).Scan(&exists).Error; err != nil {
			return 0, 0, err
		}
		if !exists {
			return 0, 0, entity.ErrNotFound
		}
		return 0, 0, entity.ErrInsufficientStock
	}
	return row.Stock - delta, row.Stock, nil
}

// LockStock reads the stock with FOR UPDATE: the row stays locked until the transaction ends,
// so a computation based on it (stock opname adjustment) cannot race with another change.
func (r *InventoryRepository) LockStock(ctx context.Context, productID int64) (int64, error) {
	var row struct{ Stock int64 }
	res := conn(ctx, r.db).Raw(`SELECT stock FROM products WHERE id = ? FOR UPDATE`, productID).Scan(&row)
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected == 0 {
		return 0, entity.ErrNotFound
	}
	return row.Stock, nil
}

func (r *InventoryRepository) InsertMovement(ctx context.Context, m entity.NewStockMovement) (int64, error) {
	var id int64
	err := conn(ctx, r.db).Raw(`INSERT INTO stock_movements
		(product_id, order_id, type, quantity_change, stock_before, stock_after, reason, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		m.ProductID, m.OrderID, m.Type, m.QuantityChange, m.StockBefore, m.StockAfter, m.Reason, m.CreatedBy).Scan(&id).Error
	if err != nil {
		return 0, mapError(err, false)
	}
	return id, nil
}

type movementRow struct {
	ID             int64
	ProductID      int64
	ProductSKU     string
	ProductName    string
	OrderID        *int64
	Type           string
	QuantityChange int64
	StockBefore    int64
	StockAfter     int64
	Reason         string
	CreatedBy      int64
	CreatedByName  string
	CreatedAt      time.Time
}

const movementColumns = `m.id, m.product_id, p.sku AS product_sku, p.name AS product_name, m.order_id, m.type,
	m.quantity_change, m.stock_before, m.stock_after, m.reason, m.created_by, u.name AS created_by_name, m.created_at`

func movementsFrom(q *gorm.DB) *gorm.DB {
	return q.Table("stock_movements AS m").
		Joins("JOIN products p ON p.id = m.product_id").
		Joins("JOIN users u ON u.id = m.created_by")
}

func (r *InventoryRepository) GetMovement(ctx context.Context, id int64) (entity.StockMovement, error) {
	var row movementRow
	res := movementsFrom(conn(ctx, r.db)).Select(movementColumns).Where("m.id = ?", id).Scan(&row)
	if res.Error != nil {
		return entity.StockMovement{}, res.Error
	}
	if res.RowsAffected == 0 {
		return entity.StockMovement{}, entity.ErrNotFound
	}
	return row.toEntity(), nil
}

func (r *InventoryRepository) ListMovements(ctx context.Context, f entity.StockMovementFilter) ([]entity.StockMovement, int64, error) {
	filtered := func() *gorm.DB {
		q := movementsFrom(conn(ctx, r.db))
		if f.ProductID != nil {
			q = q.Where("m.product_id = ?", *f.ProductID)
		}
		if f.Type != nil {
			q = q.Where("m.type = ?", *f.Type)
		}
		if f.From != nil {
			q = q.Where("m.created_at >= ?", *f.From)
		}
		if f.To != nil {
			q = q.Where("m.created_at < ?", *f.To)
		}
		return q
	}
	var total int64
	if err := filtered().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []entity.StockMovement{}, 0, nil
	}
	var rows []movementRow
	err := filtered().Select(movementColumns).Clauses(orderBy(f.Sort)).
		Limit(f.Page.Limit).Offset(f.Page.Offset()).Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]entity.StockMovement, len(rows))
	for i, row := range rows {
		out[i] = row.toEntity()
	}
	return out, total, nil
}

func (row movementRow) toEntity() entity.StockMovement {
	return entity.StockMovement{
		ID:             row.ID,
		Product:        entity.ProductRef{ID: row.ProductID, SKU: row.ProductSKU, Name: row.ProductName},
		OrderID:        row.OrderID,
		Type:           row.Type,
		QuantityChange: row.QuantityChange,
		StockBefore:    row.StockBefore,
		StockAfter:     row.StockAfter,
		Reason:         row.Reason,
		CreatedBy:      entity.UserRef{ID: row.CreatedBy, Name: row.CreatedByName},
		CreatedAt:      row.CreatedAt,
	}
}
