package usecase

import (
	"context"
	"errors"
	"strings"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
)

// Feature specific error codes. Clients can rely on these values.
var (
	ErrCategoryNotFound  = apperror.NotFound("CATEGORY_NOT_FOUND", "category not found")
	ErrCategoryNameTaken = apperror.Conflict("CATEGORY_NAME_TAKEN", "a category with this name already exists")
	ErrCategoryInUse     = apperror.Conflict("CATEGORY_IN_USE", "category still has products")
)

func (u *usecase) List(ctx context.Context, f entity.CategoryFilter) ([]entity.Category, int64, error) {
	items, total, err := u.repo.List(ctx, f)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	return items, total, nil
}

func (u *usecase) Get(ctx context.Context, id int64) (entity.Category, error) {
	c, err := u.repo.GetByID(ctx, id)
	if err != nil {
		return entity.Category{}, translate(err)
	}
	return c, nil
}

func (u *usecase) Create(ctx context.Context, in CategoryInput) (entity.Category, error) {
	c, err := u.repo.Create(ctx, normalize(entity.Category{}, in))
	if err != nil {
		return entity.Category{}, translate(err)
	}
	u.log.InfoContext(ctx, "category created", "op", "category.create", "category_id", c.ID)
	return c, nil
}

func (u *usecase) Update(ctx context.Context, id int64, in CategoryInput) (entity.Category, error) {
	c, err := u.repo.Update(ctx, normalize(entity.Category{ID: id}, in))
	if err != nil {
		return entity.Category{}, translate(err)
	}
	u.log.InfoContext(ctx, "category updated", "op", "category.update", "category_id", c.ID)
	return c, nil
}

func (u *usecase) Delete(ctx context.Context, id int64) error {
	if err := u.repo.Delete(ctx, id); err != nil {
		return translate(err)
	}
	u.log.InfoContext(ctx, "category deleted", "op", "category.delete", "category_id", id)
	return nil
}

func normalize(c entity.Category, in CategoryInput) entity.Category {
	c.Name = strings.Join(strings.Fields(in.Name), " ") // trim and collapse inner whitespace
	c.Description = strings.TrimSpace(in.Description)
	return c
}

// translate turns repository outcomes into client facing errors. Uniqueness is enforced by
// the database index (case-insensitive), so concurrent creates cannot both succeed.
func translate(err error) error {
	switch {
	case errors.Is(err, entity.ErrNotFound):
		return ErrCategoryNotFound
	case errors.Is(err, entity.ErrDuplicate):
		return ErrCategoryNameTaken
	case errors.Is(err, entity.ErrReferenced):
		return ErrCategoryInUse
	default:
		return apperror.Internal(err)
	}
}
