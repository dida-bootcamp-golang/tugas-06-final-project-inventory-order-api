package usecase

import (
	"context"
	"log/slog"

	"inventory-order-api/internal/entity"
)

// Repository is defined here, by its consumer, and lists only what this usecase needs.
// internal/repository/postgres.CategoryRepository satisfies it.
type Repository interface {
	List(ctx context.Context, f entity.CategoryFilter) ([]entity.Category, int64, error)
	GetByID(ctx context.Context, id int64) (entity.Category, error)
	Create(ctx context.Context, c entity.Category) (entity.Category, error)
	Update(ctx context.Context, c entity.Category) (entity.Category, error)
	Delete(ctx context.Context, id int64) error
}

type Usecase interface {
	List(ctx context.Context, f entity.CategoryFilter) ([]entity.Category, int64, error)
	Get(ctx context.Context, id int64) (entity.Category, error)
	Create(ctx context.Context, in CategoryInput) (entity.Category, error)
	Update(ctx context.Context, id int64, in CategoryInput) (entity.Category, error)
	Delete(ctx context.Context, id int64) error
}

// CategoryInput is the application input. The handler maps its request DTO into it.
type CategoryInput struct {
	Name        string
	Description string
}

type usecase struct {
	repo Repository
	log  *slog.Logger
}

func New(repo Repository, log *slog.Logger) Usecase {
	return &usecase{repo: repo, log: log.With("feature", "category")}
}
