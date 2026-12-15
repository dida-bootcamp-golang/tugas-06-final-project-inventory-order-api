package usecase

import (
	"context"
	"log/slog"

	"inventory-order-api/internal/entity"
)

// Repository: internal/repository/postgres.InventoryRepository satisfies it.
type Repository interface {
	ChangeStock(ctx context.Context, productID, delta int64) (before, after int64, err error)
	LockStock(ctx context.Context, productID int64) (int64, error)
	InsertMovement(ctx context.Context, m entity.NewStockMovement) (int64, error)
	GetMovement(ctx context.Context, id int64) (entity.StockMovement, error)
	ListMovements(ctx context.Context, f entity.StockMovementFilter) ([]entity.StockMovement, int64, error)
}

// TxManager: internal/repository/postgres.TxManager satisfies it.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type Usecase interface {
	StockIn(ctx context.Context, actorID, productID, quantity int64, reason string) (entity.StockMovement, error)
	StockOut(ctx context.Context, actorID, productID, quantity int64, reason string) (entity.StockMovement, error)
	Adjust(ctx context.Context, actorID, productID, countedStock int64, reason string) (entity.StockMovement, error)
	List(ctx context.Context, f entity.StockMovementFilter) ([]entity.StockMovement, int64, error)
}

type usecase struct {
	repo Repository
	tx   TxManager
	log  *slog.Logger
}

func New(repo Repository, tx TxManager, log *slog.Logger) Usecase {
	return &usecase{repo: repo, tx: tx, log: log.With("feature", "inventory")}
}
