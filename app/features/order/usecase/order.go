package usecase

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
)

var (
	ErrOrderNotFound     = apperror.NotFound("ORDER_NOT_FOUND", "order not found")
	ErrInvalidOrderState = apperror.Conflict("INVALID_ORDER_STATE", "only confirmed orders can be completed or cancelled")
	ErrCustomerNotFound  = apperror.BusinessRule("CUSTOMER_NOT_FOUND", "customer does not exist")
	ErrCustomerInactive  = apperror.BusinessRule("CUSTOMER_INACTIVE", "customer is inactive")
	ErrAmountOverflow    = apperror.BusinessRule("AMOUNT_OVERFLOW", "order total exceeds the supported maximum")
	ErrStockLimit        = apperror.BusinessRule("STOCK_LIMIT_EXCEEDED", "restored stock exceeds the supported maximum")
)

// itemError builds a fresh error per call so the shared sentinels are never mutated.
func itemError(kind apperror.Kind, code, message string, index int, detail string) *apperror.Error {
	e := apperror.New(kind, code, message)
	e.Details = []apperror.FieldError{{Field: fmt.Sprintf("items[%d].product_id", index), Message: detail}}
	return e
}

// Create runs the whole order in one transaction: customer check, product lock, pricing, order + items +
// history, then stock and ledger per line. Any error rolls every table back.
func (u *usecase) Create(ctx context.Context, in entity.NewOrder) (entity.Order, error) {
	var order entity.Order
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		active, err := u.orders.CustomerIsActive(ctx, in.CustomerID)
		if errors.Is(err, entity.ErrNotFound) {
			return ErrCustomerNotFound
		}
		if err != nil {
			return err
		}
		if !active {
			return ErrCustomerInactive
		}

		ids := make([]int64, len(in.Items))
		index := make(map[int64]int, len(in.Items))
		for i, it := range in.Items {
			ids[i] = it.ProductID
			index[it.ProductID] = i
		}
		locked, err := u.orders.LockProducts(ctx, ids)
		if err != nil {
			return err
		}
		prices := make(map[int64]int64, len(locked))
		for _, p := range locked {
			if !p.IsActive {
				return itemError(apperror.KindBusinessRule, "PRODUCT_INACTIVE", "product is inactive", index[p.ID], fmt.Sprintf("product %d is inactive", p.ID))
			}
			prices[p.ID] = p.Price
		}
		for i, it := range in.Items {
			if _, ok := prices[it.ProductID]; !ok {
				return itemError(apperror.KindBusinessRule, "PRODUCT_NOT_FOUND", "product does not exist", i, fmt.Sprintf("product %d does not exist", it.ProductID))
			}
		}

		lines, total, err := entity.PriceLines(in.Items, prices)
		if err != nil {
			return ErrAmountOverflow
		}
		orderID, err := u.orders.InsertOrder(ctx, in.CustomerID, in.CreatedBy, strings.TrimSpace(in.Notes), total)
		if err != nil {
			return err
		}
		if err := u.orders.InsertItems(ctx, orderID, lines); err != nil {
			return err
		}
		if err := u.orders.InsertHistory(ctx, orderID, nil, entity.OrderConfirmed, "", in.CreatedBy); err != nil {
			return err
		}

		// Same order as LockProducts, so two orders never wait on each other in opposite directions.
		byProduct := slices.Clone(lines)
		slices.SortFunc(byProduct, func(a, b entity.PricedLine) int { return cmp.Compare(a.ProductID, b.ProductID) })
		for _, l := range byProduct {
			if err := u.moveStock(ctx, orderID, l.ProductID, -l.Quantity, entity.MovementSale, "", in.CreatedBy); err != nil {
				if errors.Is(err, entity.ErrInsufficientStock) {
					return itemError(apperror.KindConflict, "INSUFFICIENT_STOCK", "not enough stock", index[l.ProductID], fmt.Sprintf("product %d has less than %d in stock", l.ProductID, l.Quantity))
				}
				return err
			}
		}

		// Read back inside the transaction: once COMMIT succeeds, the response is already built.
		order, err = u.orders.GetDetail(ctx, orderID)
		return err
	})
	if err != nil {
		return entity.Order{}, translate(err)
	}
	u.log.InfoContext(ctx, "order created", "op", "order.create", "order_id", order.ID, "items", len(order.Items), "total_amount", order.TotalAmount)
	return order, nil
}

func (u *usecase) moveStock(ctx context.Context, orderID, productID, delta int64, typ, reason string, actorID int64) error {
	before, after, err := u.stock.ChangeStock(ctx, productID, delta)
	if err != nil {
		return err
	}
	_, err = u.stock.InsertMovement(ctx, entity.NewStockMovement{
		ProductID: productID, OrderID: &orderID, Type: typ, QuantityChange: delta,
		StockBefore: before, StockAfter: after, Reason: reason, CreatedBy: actorID,
	})
	return err
}

func (u *usecase) Complete(ctx context.Context, actorID, id int64) (entity.Order, error) {
	var order entity.Order
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := u.orders.Complete(ctx, id); err != nil {
			return err
		}
		from := entity.OrderConfirmed
		if err := u.orders.InsertHistory(ctx, id, &from, entity.OrderCompleted, "", actorID); err != nil {
			return err
		}
		var err error
		order, err = u.orders.GetDetail(ctx, id)
		return err
	})
	if err != nil {
		return entity.Order{}, translate(err)
	}
	u.log.InfoContext(ctx, "order completed", "op", "order.complete", "order_id", id)
	return order, nil
}

// Cancel flips the status first: the conditional UPDATE is the guard that makes a second cancel
// (or cancel after complete) fail before any stock is restored.
func (u *usecase) Cancel(ctx context.Context, actorID, id int64, reason string) (entity.Order, error) {
	reason = strings.TrimSpace(reason)
	var order entity.Order
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := u.orders.Cancel(ctx, id); err != nil {
			return err
		}
		lines, err := u.orders.Lines(ctx, id)
		if err != nil {
			return err
		}
		for _, l := range lines {
			if err := u.moveStock(ctx, id, l.ProductID, l.Quantity, entity.MovementSaleCancel, reason, actorID); err != nil {
				return err
			}
		}
		from := entity.OrderConfirmed
		if err := u.orders.InsertHistory(ctx, id, &from, entity.OrderCancelled, reason, actorID); err != nil {
			return err
		}
		order, err = u.orders.GetDetail(ctx, id)
		return err
	})
	if err != nil {
		return entity.Order{}, translate(err)
	}
	u.log.InfoContext(ctx, "order cancelled", "op", "order.cancel", "order_id", id)
	return order, nil
}

func (u *usecase) Get(ctx context.Context, id int64) (entity.Order, error) {
	o, err := u.orders.GetDetail(ctx, id)
	if err != nil {
		return entity.Order{}, translate(err)
	}
	return o, nil
}

func (u *usecase) List(ctx context.Context, f entity.OrderFilter) ([]entity.Order, int64, error) {
	items, total, err := u.orders.List(ctx, f)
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
		return ErrOrderNotFound
	case errors.Is(err, entity.ErrStateConflict):
		return ErrInvalidOrderState
	case errors.Is(err, entity.ErrOutOfRange):
		return ErrStockLimit
	default:
		return apperror.Internal(err)
	}
}
