package usecase

import (
	"context"
	"log/slog"

	"inventory-order-api/internal/entity"
)

// Repository: internal/repository/postgres.CustomerRepository satisfies it.
type Repository interface {
	List(ctx context.Context, f entity.CustomerFilter) ([]entity.Customer, int64, error)
	GetByID(ctx context.Context, id int64) (entity.Customer, error)
	Create(ctx context.Context, w entity.CustomerWrite) (entity.Customer, error)
	Update(ctx context.Context, id int64, w entity.CustomerWrite) (entity.Customer, error)
	Delete(ctx context.Context, id int64) error
}

type Usecase interface {
	List(ctx context.Context, f entity.CustomerFilter) ([]entity.Customer, int64, error)
	Get(ctx context.Context, id int64) (entity.Customer, error)
	Create(ctx context.Context, w entity.CustomerWrite) (entity.Customer, error)
	Update(ctx context.Context, id int64, w entity.CustomerWrite) (entity.Customer, error)
	Delete(ctx context.Context, id int64) error
}

type usecase struct {
	repo Repository
	log  *slog.Logger
}

func New(repo Repository, log *slog.Logger) Usecase {
	return &usecase{repo: repo, log: log.With("feature", "customer")}
}
