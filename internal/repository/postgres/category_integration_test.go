//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"inventory-order-api/common/query"
	"inventory-order-api/internal/entity"
	repo "inventory-order-api/internal/repository/postgres"
	"inventory-order-api/internal/testutil"
)

func filter(search, col string, desc bool, page, limit int) entity.CategoryFilter {
	return entity.CategoryFilter{
		Search: search,
		Sort:   query.Sort{Column: col, Desc: desc},
		Page:   query.Page{Page: page, Limit: limit},
	}
}

func TestCategoryCRUD(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewCategoryRepository(db)
	ctx := context.Background()

	created, err := r.Create(ctx, entity.Category{Name: "Alat Tulis", Description: "pulpen"})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || created.CreatedAt.IsZero() {
		t.Fatalf("created = %+v", created)
	}

	got, err := r.GetByID(ctx, created.ID)
	if err != nil || got.Name != "Alat Tulis" {
		t.Fatalf("get = %+v, %v", got, err)
	}
	if !got.CreatedAt.Equal(created.CreatedAt) || !got.UpdatedAt.Equal(created.UpdatedAt) {
		t.Errorf("Create returned timestamps %v/%v, stored %v/%v", created.CreatedAt, created.UpdatedAt, got.CreatedAt, got.UpdatedAt)
	}

	updated, err := r.Update(ctx, entity.Category{ID: created.ID, Name: "ATK", Description: ""})
	if err != nil || updated.Name != "ATK" || !updated.UpdatedAt.After(created.UpdatedAt) && !updated.UpdatedAt.Equal(created.UpdatedAt) {
		t.Fatalf("update = %+v, %v", updated, err)
	}
	if !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Error("created_at must not change on update")
	}

	if err := r.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.GetByID(ctx, created.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	if _, err := r.Update(ctx, entity.Category{ID: created.ID, Name: "x"}); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("update missing: %v", err)
	}
	if err := r.Delete(ctx, created.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("delete missing: %v", err)
	}
}

func TestCategoryNameIsUniqueCaseInsensitive(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewCategoryRepository(db)
	ctx := context.Background()
	if _, err := r.Create(ctx, entity.Category{Name: "Kertas"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Create(ctx, entity.Category{Name: "KERTAS"}); !errors.Is(err, entity.ErrDuplicate) {
		t.Fatalf("err = %v, want ErrDuplicate", err)
	}
}

func TestCategoryInUseCannotBeDeleted(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewCategoryRepository(db)
	ctx := context.Background()
	c, _ := r.Create(ctx, entity.Category{Name: "Kertas"})
	if err := db.Exec(`INSERT INTO products (sku, name, category_id, price) VALUES ('KRT-1', 'HVS', ?, 1000)`, c.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(ctx, c.ID); !errors.Is(err, entity.ErrReferenced) {
		t.Fatalf("err = %v, want ErrReferenced", err)
	}
}

func TestCategoryListSearchSortPaginate(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewCategoryRepository(db)
	ctx := context.Background()
	for _, n := range []string{"Alat Tulis", "Kertas", "Perlengkapan Kantor", "Diskon 50%", "snake_case"} {
		if _, err := r.Create(ctx, entity.Category{Name: n}); err != nil {
			t.Fatal(err)
		}
	}

	items, total, err := r.List(ctx, filter("", "name", false, 1, 2))
	if err != nil || total != 5 || len(items) != 2 || items[0].Name != "Alat Tulis" || items[1].Name != "Diskon 50%" {
		t.Fatalf("page 1 = %v total=%d err=%v", names(items), total, err)
	}
	items, _, _ = r.List(ctx, filter("", "name", false, 3, 2))
	if len(items) != 1 || items[0].Name != "snake_case" {
		t.Fatalf("page 3 = %v", names(items))
	}
	items, total, _ = r.List(ctx, filter("", "name", false, 9, 2))
	if len(items) != 0 || total != 5 {
		t.Fatalf("out of range page = %v total=%d", names(items), total)
	}

	// Count uses the same filter as the page query.
	items, total, _ = r.List(ctx, filter("KAN", "name", false, 1, 10))
	if total != 1 || items[0].Name != "Perlengkapan Kantor" {
		t.Fatalf("search = %v total=%d", names(items), total)
	}

	// LIKE wildcards are matched literally.
	if _, total, _ = r.List(ctx, filter("%", "name", false, 1, 10)); total != 1 {
		t.Errorf("search %% matched %d rows, want 1", total)
	}
	if _, total, _ = r.List(ctx, filter("_", "name", false, 1, 10)); total != 1 {
		t.Errorf("search _ matched %d rows, want 1", total)
	}
}

// Regression for boilerplate issue B4: search input is bound as a parameter, never concatenated.
func TestCategorySearchSQLInjectionIsInert(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewCategoryRepository(db)
	ctx := context.Background()
	_, _ = r.Create(ctx, entity.Category{Name: "Kertas"})

	for _, payload := range []string{
		`'; DROP TABLE categories; --`,
		`' OR '1'='1`,
		`%' OR 1=1 --`,
	} {
		_, total, err := r.List(ctx, filter(payload, "name", false, 1, 10))
		if err != nil || total != 0 {
			t.Errorf("payload %q: total=%d err=%v", payload, total, err)
		}
	}
	if _, total, _ := r.List(ctx, filter("", "name", false, 1, 10)); total != 1 {
		t.Fatal("categories table was modified")
	}
}

func TestTxManagerRollsBackAndJoins(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewCategoryRepository(db)
	tx := repo.NewTxManager(db)
	ctx := context.Background()
	boom := errors.New("fail after write")

	err := tx.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := r.Create(ctx, entity.Category{Name: "A"}); err != nil {
			return err
		}
		// Nested call joins the same transaction instead of committing separately.
		return tx.WithinTx(ctx, func(ctx context.Context) error {
			if _, err := r.Create(ctx, entity.Category{Name: "B"}); err != nil {
				return err
			}
			return boom
		})
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if _, total, _ := r.List(ctx, filter("", "name", false, 1, 10)); total != 0 {
		t.Fatalf("rollback left %d rows", total)
	}

	if err := tx.WithinTx(ctx, func(ctx context.Context) error {
		_, err := r.Create(ctx, entity.Category{Name: "C"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, total, _ := r.List(ctx, filter("", "name", false, 1, 10)); total != 1 {
		t.Fatalf("commit: total = %d", total)
	}
}

func names(items []entity.Category) []string {
	out := make([]string, len(items))
	for i, c := range items {
		out[i] = c.Name
	}
	return out
}
