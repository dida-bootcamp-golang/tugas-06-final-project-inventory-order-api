package usecase

import (
	"context"
	"errors"
	"strings"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
)

var (
	ErrCustomerNotFound   = apperror.NotFound("CUSTOMER_NOT_FOUND", "customer not found")
	ErrCustomerEmailTaken = apperror.Conflict("CUSTOMER_EMAIL_TAKEN", "a customer with this email already exists")
	ErrCustomerHasOrders  = apperror.Conflict("CUSTOMER_HAS_ORDERS", "customer has orders; deactivate it with is_active=false instead")
)

func (u *usecase) List(ctx context.Context, f entity.CustomerFilter) ([]entity.Customer, int64, error) {
	items, total, err := u.repo.List(ctx, f)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	return items, total, nil
}

func (u *usecase) Get(ctx context.Context, id int64) (entity.Customer, error) {
	c, err := u.repo.GetByID(ctx, id)
	if err != nil {
		return entity.Customer{}, translate(err)
	}
	return c, nil
}

func (u *usecase) Create(ctx context.Context, w entity.CustomerWrite) (entity.Customer, error) {
	c, err := u.repo.Create(ctx, normalize(w))
	if err != nil {
		return entity.Customer{}, translate(err)
	}
	u.log.InfoContext(ctx, "customer created", "op", "customer.create", "customer_id", c.ID)
	return c, nil
}

func (u *usecase) Update(ctx context.Context, id int64, w entity.CustomerWrite) (entity.Customer, error) {
	c, err := u.repo.Update(ctx, id, normalize(w))
	if err != nil {
		return entity.Customer{}, translate(err)
	}
	u.log.InfoContext(ctx, "customer updated", "op", "customer.update", "customer_id", c.ID)
	return c, nil
}

func (u *usecase) Delete(ctx context.Context, id int64) error {
	if err := u.repo.Delete(ctx, id); err != nil {
		return translate(err)
	}
	u.log.InfoContext(ctx, "customer deleted", "op", "customer.delete", "customer_id", id)
	return nil
}

// normalize: blank email becomes nil (NULL), so any number of customers can have no email.
func normalize(w entity.CustomerWrite) entity.CustomerWrite {
	w.Name = strings.Join(strings.Fields(w.Name), " ")
	w.Phone = strings.TrimSpace(w.Phone)
	w.Address = strings.TrimSpace(w.Address)
	if w.Email != nil {
		e := strings.ToLower(strings.TrimSpace(*w.Email))
		if e == "" {
			w.Email = nil
		} else {
			w.Email = &e
		}
	}
	return w
}

func translate(err error) error {
	switch {
	case errors.Is(err, entity.ErrNotFound):
		return ErrCustomerNotFound
	case errors.Is(err, entity.ErrDuplicate):
		return ErrCustomerEmailTaken
	case errors.Is(err, entity.ErrReferenced):
		return ErrCustomerHasOrders
	default:
		return apperror.Internal(err)
	}
}
