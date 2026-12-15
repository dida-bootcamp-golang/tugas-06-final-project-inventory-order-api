package usecase

import (
	"context"
	"errors"
	"strings"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
)

var (
	ErrProductNotFound  = apperror.NotFound("PRODUCT_NOT_FOUND", "product not found")
	ErrSKUTaken         = apperror.Conflict("SKU_TAKEN", "a product with this sku already exists")
	ErrCategoryNotFound = apperror.BusinessRule("CATEGORY_NOT_FOUND", "category does not exist")
	ErrProductInUse     = apperror.Conflict("PRODUCT_IN_USE", "product has orders or stock movements; deactivate it with is_active=false instead")
)

func (u *usecase) List(ctx context.Context, f entity.ProductFilter) ([]entity.Product, int64, error) {
	items, total, err := u.repo.List(ctx, f)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	return items, total, nil
}

func (u *usecase) Get(ctx context.Context, id int64) (entity.Product, error) {
	p, err := u.repo.GetByID(ctx, id)
	if err != nil {
		return entity.Product{}, translate(err)
	}
	return p, nil
}

func (u *usecase) Create(ctx context.Context, w entity.ProductWrite) (entity.Product, error) {
	p, err := u.repo.Create(ctx, normalize(w))
	if err != nil {
		return entity.Product{}, translate(err)
	}
	u.log.InfoContext(ctx, "product created", "op", "product.create", "product_id", p.ID)
	return p, nil
}

func (u *usecase) Update(ctx context.Context, id int64, w entity.ProductWrite) (entity.Product, error) {
	p, err := u.repo.Update(ctx, id, normalize(w))
	if err != nil {
		return entity.Product{}, translate(err)
	}
	u.log.InfoContext(ctx, "product updated", "op", "product.update", "product_id", p.ID)
	return p, nil
}

func (u *usecase) Delete(ctx context.Context, id int64) error {
	if err := u.repo.Delete(ctx, id); err != nil {
		return translate(err)
	}
	u.log.InfoContext(ctx, "product deleted", "op", "product.delete", "product_id", id)
	return nil
}

func normalize(w entity.ProductWrite) entity.ProductWrite {
	w.SKU = strings.TrimSpace(w.SKU)
	w.Name = strings.Join(strings.Fields(w.Name), " ")
	w.Description = strings.TrimSpace(w.Description)
	return w
}

// The database decides existence and uniqueness (FK and unique index), so there is no
// check-then-insert race: a pre-check could pass and still lose to a concurrent write.
func translate(err error) error {
	switch {
	case errors.Is(err, entity.ErrNotFound):
		return ErrProductNotFound
	case errors.Is(err, entity.ErrDuplicate):
		return ErrSKUTaken
	case errors.Is(err, entity.ErrInvalidReference):
		return ErrCategoryNotFound
	case errors.Is(err, entity.ErrReferenced):
		return ErrProductInUse
	default:
		return apperror.Internal(err)
	}
}
