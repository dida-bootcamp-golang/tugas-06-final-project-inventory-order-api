package postgres

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"inventory-order-api/internal/entity"
	model "inventory-order-api/internal/model/postgres"
)

type CustomerRepository struct{ db *gorm.DB }

func NewCustomerRepository(db *gorm.DB) *CustomerRepository { return &CustomerRepository{db: db} }

func (r *CustomerRepository) List(ctx context.Context, f entity.CustomerFilter) ([]entity.Customer, int64, error) {
	filtered := func() *gorm.DB {
		q := conn(ctx, r.db).Model(&model.Customer{})
		if f.Search != "" {
			p := likePattern(f.Search)
			q = q.Where("(name ILIKE ? OR email ILIKE ? OR phone ILIKE ?)", p, p, p)
		}
		if f.IsActive != nil {
			q = q.Where("is_active = ?", *f.IsActive)
		}
		return q
	}
	var total int64
	if err := filtered().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []entity.Customer{}, 0, nil
	}
	var rows []model.Customer
	err := filtered().Clauses(orderBy(f.Sort)).Limit(f.Page.Limit).Offset(f.Page.Offset()).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]entity.Customer, len(rows))
	for i, m := range rows {
		out[i] = toCustomerEntity(m)
	}
	return out, total, nil
}

func (r *CustomerRepository) GetByID(ctx context.Context, id int64) (entity.Customer, error) {
	var m model.Customer
	if err := conn(ctx, r.db).First(&m, id).Error; err != nil {
		return entity.Customer{}, mapError(err, false)
	}
	return toCustomerEntity(m), nil
}

func (r *CustomerRepository) Create(ctx context.Context, w entity.CustomerWrite) (entity.Customer, error) {
	// Raw INSERT: gorm would drop is_active=false in favour of the column default.
	var m model.Customer
	res := conn(ctx, r.db).Raw(`INSERT INTO customers (name, email, phone, address, is_active)
		VALUES (?, ?, ?, ?, COALESCE(?::boolean, TRUE)) RETURNING *`,
		w.Name, w.Email, w.Phone, w.Address, w.IsActive).Scan(&m)
	if res.Error != nil {
		return entity.Customer{}, mapError(res.Error, false)
	}
	return toCustomerEntity(m), nil
}

func (r *CustomerRepository) Update(ctx context.Context, id int64, w entity.CustomerWrite) (entity.Customer, error) {
	m := model.Customer{ID: id}
	cols := map[string]any{
		"name": w.Name, "email": w.Email, "phone": w.Phone, "address": w.Address,
		"updated_at": gorm.Expr("now()"),
	}
	if w.IsActive != nil {
		cols["is_active"] = *w.IsActive
	}
	res := conn(ctx, r.db).Model(&m).Clauses(clause.Returning{}).Updates(cols)
	if res.Error != nil {
		return entity.Customer{}, mapError(res.Error, false)
	}
	if res.RowsAffected == 0 {
		return entity.Customer{}, entity.ErrNotFound
	}
	return toCustomerEntity(m), nil
}

// Delete fails with entity.ErrReferenced while orders point at the customer.
func (r *CustomerRepository) Delete(ctx context.Context, id int64) error {
	res := conn(ctx, r.db).Delete(&model.Customer{}, id)
	if res.Error != nil {
		return mapError(res.Error, true)
	}
	if res.RowsAffected == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func toCustomerEntity(m model.Customer) entity.Customer {
	return entity.Customer{
		ID: m.ID, Name: m.Name, Email: m.Email, Phone: m.Phone, Address: m.Address,
		IsActive: m.IsActive, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}
