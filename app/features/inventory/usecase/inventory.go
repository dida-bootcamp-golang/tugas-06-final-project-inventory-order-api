package usecase

import (
	"context"
	"errors"
	"strings"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
)

var (
	ErrProductNotFound    = apperror.NotFound("PRODUCT_NOT_FOUND", "product not found")
	ErrInsufficientStock  = apperror.Conflict("INSUFFICIENT_STOCK", "not enough stock for this operation")
	ErrNoStockChange      = apperror.BusinessRule("NO_STOCK_CHANGE", "counted stock equals the current stock; nothing to adjust")
	ErrStockLimitExceeded = apperror.BusinessRule("STOCK_LIMIT_EXCEEDED", "resulting stock exceeds the supported maximum")
)

func (u *usecase) StockIn(ctx context.Context, actorID, productID, quantity int64, reason string) (entity.StockMovement, error) {
	return u.apply(ctx, actorID, productID, entity.MovementStockIn, quantity, reason)
}

func (u *usecase) StockOut(ctx context.Context, actorID, productID, quantity int64, reason string) (entity.StockMovement, error) {
	return u.apply(ctx, actorID, productID, entity.MovementStockOut, -quantity, reason)
}

// apply changes the stock and writes the ledger row in one transaction. The movement is read back
// inside the same transaction, so a committed change is never reported as a failure.
func (u *usecase) apply(ctx context.Context, actorID, productID int64, typ string, delta int64, reason string) (entity.StockMovement, error) {
	var mv entity.StockMovement
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		before, after, err := u.repo.ChangeStock(ctx, productID, delta)
		if err != nil {
			return err
		}
		mv, err = u.record(ctx, actorID, productID, typ, delta, before, after, reason)
		return err
	})
	if err != nil {
		return entity.StockMovement{}, translate(err)
	}
	u.log.InfoContext(ctx, "stock changed", "op", "inventory."+typ, "product_id", productID, "quantity_change", delta, "stock_after", mv.StockAfter)
	return mv, nil
}

// Adjust sets the stock to a counted value (stock opname). The row is locked first, so the difference
// is computed from a value no one else can change before this transaction commits.
func (u *usecase) Adjust(ctx context.Context, actorID, productID, countedStock int64, reason string) (entity.StockMovement, error) {
	var mv entity.StockMovement
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		current, err := u.repo.LockStock(ctx, productID)
		if err != nil {
			return err
		}
		delta := countedStock - current
		if delta == 0 {
			return ErrNoStockChange
		}
		before, after, err := u.repo.ChangeStock(ctx, productID, delta)
		if err != nil {
			return err
		}
		mv, err = u.record(ctx, actorID, productID, entity.MovementAdjustment, delta, before, after, reason)
		return err
	})
	if err != nil {
		return entity.StockMovement{}, translate(err)
	}
	u.log.InfoContext(ctx, "stock adjusted", "op", "inventory.adjustment", "product_id", productID, "quantity_change", mv.QuantityChange, "stock_after", mv.StockAfter)
	return mv, nil
}

func (u *usecase) record(ctx context.Context, actorID, productID int64, typ string, delta, before, after int64, reason string) (entity.StockMovement, error) {
	id, err := u.repo.InsertMovement(ctx, entity.NewStockMovement{
		ProductID: productID, Type: typ, QuantityChange: delta,
		StockBefore: before, StockAfter: after, Reason: strings.TrimSpace(reason), CreatedBy: actorID,
	})
	if err != nil {
		return entity.StockMovement{}, err
	}
	return u.repo.GetMovement(ctx, id)
}

func (u *usecase) List(ctx context.Context, f entity.StockMovementFilter) ([]entity.StockMovement, int64, error) {
	items, total, err := u.repo.ListMovements(ctx, f)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	return items, total, nil
}

func translate(err error) error {
	var appErr *apperror.Error
	switch {
	case errors.As(err, &appErr):
		return appErr
	case errors.Is(err, entity.ErrNotFound):
		return ErrProductNotFound
	case errors.Is(err, entity.ErrInsufficientStock):
		return ErrInsufficientStock
	case errors.Is(err, entity.ErrOutOfRange):
		return ErrStockLimitExceeded
	default:
		return apperror.Internal(err)
	}
}
