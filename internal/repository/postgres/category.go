package postgres

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"inventory-order-api/internal/entity"
	model "inventory-order-api/internal/model/postgres"
)

type CategoryRepository struct{ db *gorm.DB }

func NewCategoryRepository(db *gorm.DB) *CategoryRepository { return &CategoryRepository{db: db} }

func (r *CategoryRepository) List(ctx context.Context, f entity.CategoryFilter) ([]entity.Category, int64, error) {
	// The same filter is applied to COUNT and to the page query so pagination totals match.
	filtered := func() *gorm.DB {
		q := conn(ctx, r.db).Model(&model.Category{})
		if f.Search != "" {
			p := likePattern(f.Search)
			q = q.Where("name ILIKE ? OR description ILIKE ?", p, p)
		}
		return q
	}

	var total int64
	if err := filtered().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []entity.Category{}, 0, nil
	}

	var rows []model.Category
	err := filtered().
		Clauses(orderBy(f.Sort)).
		Limit(f.Page.Limit).
		Offset(f.Page.Offset()).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}

	out := make([]entity.Category, len(rows))
	for i, m := range rows {
		out[i] = toCategoryEntity(m)
	}
	return out, total, nil
}

func (r *CategoryRepository) GetByID(ctx context.Context, id int64) (entity.Category, error) {
	var m model.Category
	if err := conn(ctx, r.db).First(&m, id).Error; err != nil {
		return entity.Category{}, mapError(err, false)
	}
	return toCategoryEntity(m), nil
}

func (r *CategoryRepository) Create(ctx context.Context, c entity.Category) (entity.Category, error) {
	m := model.Category{Name: c.Name, Description: c.Description}
	// RETURNING: timestamps come back as stored (microseconds), not as Go generated them (nanoseconds on Linux).
	if err := conn(ctx, r.db).Clauses(clause.Returning{}).Create(&m).Error; err != nil {
		return entity.Category{}, mapError(err, false)
	}
	return toCategoryEntity(m), nil
}

func (r *CategoryRepository) Update(ctx context.Context, c entity.Category) (entity.Category, error) {
	m := model.Category{ID: c.ID}
	// Only the listed columns can change: id and created_at are never taken from input.
	res := conn(ctx, r.db).Model(&m).Clauses(clause.Returning{}).Updates(map[string]any{
		"name":        c.Name,
		"description": c.Description,
		"updated_at":  gorm.Expr("now()"),
	})
	if res.Error != nil {
		return entity.Category{}, mapError(res.Error, false)
	}
	if res.RowsAffected == 0 {
		return entity.Category{}, entity.ErrNotFound
	}
	return toCategoryEntity(m), nil
}

func (r *CategoryRepository) Delete(ctx context.Context, id int64) error {
	res := conn(ctx, r.db).Delete(&model.Category{}, id)
	if res.Error != nil {
		return mapError(res.Error, true)
	}
	if res.RowsAffected == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func toCategoryEntity(m model.Category) entity.Category {
	return entity.Category{
		ID:          m.ID,
		Name:        m.Name,
		Description: m.Description,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
}
