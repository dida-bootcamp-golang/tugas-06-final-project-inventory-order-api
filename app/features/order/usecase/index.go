package usecase

import (
	"context"
	"log/slog"

	"inventory-order-api/internal/entity"
)

// OrderRepository: internal/repository/postgres.OrderRepository satisfies it.
type OrderRepository interface {
	CustomerIsActive(ctx context.Context, id int64) (bool, error)
	LockProducts(ctx context.Context, ids []int64) ([]entity.OrderProduct, error)
	InsertOrder(ctx context.Context, customerID, createdBy int64, notes string, total int64) (int64, error)
	InsertItems(ctx context.Context, orderID int64, lines []entity.PricedLine) error
	InsertHistory(ctx context.Context, orderID int64, from *string, to, reason string, changedBy int64) error
	Complete(ctx context.Context, id int64) error
	Cancel(ctx context.Context, id int64) error
	Lines(ctx context.Context, orderID int64) ([]entity.PricedLine, error)
	GetDetail(ctx context.Context, id int64) (entity.Order, error)
	List(ctx context.Context, f entity.OrderFilter) ([]entity.Order, int64, error)
}

// StockRepository: internal/repository/postgres.InventoryRepository satisfies it (shared with T4).
type StockRepository interface {
	ChangeStock(ctx context.Context, productID, delta int64) (before, after int64, err error)
	InsertMovement(ctx context.Context, m entity.NewStockMovement) (int64, error)
}

type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type Usecase interface {
	Create(ctx context.Context, in entity.NewOrder) (entity.Order, error)
	Get(ctx context.Context, id int64) (entity.Order, error)
	List(ctx context.Context, f entity.OrderFilter) ([]entity.Order, int64, error)
	Complete(ctx context.Context, actorID, id int64) (entity.Order, error)
	Cancel(ctx context.Context, actorID, id int64, reason string) (entity.Order, error)
}

type usecase struct {
	orders OrderRepository
	stock  StockRepository
	tx     TxManager
	log    *slog.Logger
}

func New(orders OrderRepository, stock StockRepository, tx TxManager, log *slog.Logger) Usecase {
	return &usecase{orders: orders, stock: stock, tx: tx, log: log.With("feature", "order")}
}
