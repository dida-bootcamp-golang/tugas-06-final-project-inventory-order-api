package postgres

import (
	"context"
	"time"

	"gorm.io/gorm"

	"inventory-order-api/internal/entity"
)

// productRow is one product joined with its category name.
type productRow struct {
	ID           int64
	SKU          string
	Name         string
	Description  string
	CategoryID   int64
	CategoryName string
	Price        int64
	Stock        int64
	IsActive     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

const productColumns = `p.id, p.sku, p.name, p.description, p.category_id, c.name AS category_name,
	p.price, p.stock, p.is_active, p.created_at, p.updated_at`

// Insert and update return the joined row from the same statement, so a successful write is never
// reported as a failure because of a second read.
const (
	insertProductSQL = `WITH p AS (
		INSERT INTO products (sku, name, description, category_id, price, is_active)
		VALUES (?, ?, ?, ?, ?, COALESCE(?::boolean, TRUE))
		RETURNING *)
	SELECT ` + productColumns + ` FROM p JOIN categories c ON c.id = p.category_id`
	updateProductSQL = `WITH p AS (
		UPDATE products SET sku = ?, name = ?, description = ?, category_id = ?, price = ?,
			is_active = COALESCE(?::boolean, is_active), updated_at = now()
		WHERE id = ?
		RETURNING *)
	SELECT ` + productColumns + ` FROM p JOIN categories c ON c.id = p.category_id`
)

type ProductRepository struct{ db *gorm.DB }

func NewProductRepository(db *gorm.DB) *ProductRepository { return &ProductRepository{db: db} }

// List joins categories (one query, no N+1) because every row needs exactly one category name.
func (r *ProductRepository) List(ctx context.Context, f entity.ProductFilter) ([]entity.Product, int64, error) {
	filtered := func() *gorm.DB {
		q := conn(ctx, r.db).Table("products AS p").Joins("JOIN categories c ON c.id = p.category_id")
		if f.Search != "" {
			pat := likePattern(f.Search)
			q = q.Where("(p.name ILIKE ? OR p.sku ILIKE ?)", pat, pat)
		}
		if f.CategoryID != nil {
			q = q.Where("p.category_id = ?", *f.CategoryID)
		}
		if f.IsActive != nil {
			q = q.Where("p.is_active = ?", *f.IsActive)
		}
		if f.MinPrice != nil {
			q = q.Where("p.price >= ?", *f.MinPrice)
		}
		if f.MaxPrice != nil {
			q = q.Where("p.price <= ?", *f.MaxPrice)
		}
		if f.InStock != nil {
			if *f.InStock {
				q = q.Where("p.stock > 0")
			} else {
				q = q.Where("p.stock = 0")
			}
		}
		return q
	}

	var total int64
	if err := filtered().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []entity.Product{}, 0, nil
	}

	var rows []productRow
	err := filtered().Select(productColumns).
		Clauses(orderBy(f.Sort)).
		Limit(f.Page.Limit).
		Offset(f.Page.Offset()).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]entity.Product, len(rows))
	for i, row := range rows {
		out[i] = row.toEntity()
	}
	return out, total, nil
}

func (r *ProductRepository) GetByID(ctx context.Context, id int64) (entity.Product, error) {
	return scanProduct(conn(ctx, r.db).Raw(`SELECT `+productColumns+
		` FROM products p JOIN categories c ON c.id = p.category_id WHERE p.id = ?`, id))
}

func (r *ProductRepository) Create(ctx context.Context, w entity.ProductWrite) (entity.Product, error) {
	return scanProduct(conn(ctx, r.db).Raw(insertProductSQL, w.SKU, w.Name, w.Description, w.CategoryID, w.Price, w.IsActive))
}

func (r *ProductRepository) Update(ctx context.Context, id int64, w entity.ProductWrite) (entity.Product, error) {
	return scanProduct(conn(ctx, r.db).Raw(updateProductSQL, w.SKU, w.Name, w.Description, w.CategoryID, w.Price, w.IsActive, id))
}

// Delete fails with entity.ErrReferenced while order items or stock movements point at the product.
func (r *ProductRepository) Delete(ctx context.Context, id int64) error {
	res := conn(ctx, r.db).Exec(`DELETE FROM products WHERE id = ?`, id)
	if res.Error != nil {
		return mapError(res.Error, true)
	}
	if res.RowsAffected == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func scanProduct(q *gorm.DB) (entity.Product, error) {
	var row productRow
	res := q.Scan(&row)
	if res.Error != nil {
		return entity.Product{}, mapError(res.Error, false)
	}
	if res.RowsAffected == 0 {
		return entity.Product{}, entity.ErrNotFound
	}
	return row.toEntity(), nil
}

func (row productRow) toEntity() entity.Product {
	return entity.Product{
		ID:          row.ID,
		SKU:         row.SKU,
		Name:        row.Name,
		Description: row.Description,
		Category:    entity.CategoryRef{ID: row.CategoryID, Name: row.CategoryName},
		Price:       row.Price,
		Stock:       row.Stock,
		IsActive:    row.IsActive,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}
