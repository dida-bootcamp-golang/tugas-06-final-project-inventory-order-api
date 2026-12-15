//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"

	"inventory-order-api/common/query"
	"inventory-order-api/internal/entity"
	repo "inventory-order-api/internal/repository/postgres"
	"inventory-order-api/internal/testutil"
)

func ptr[T any](v T) *T { return &v }

func mustCategory(t *testing.T, db *gorm.DB, name string) int64 {
	t.Helper()
	c, err := repo.NewCategoryRepository(db).Create(context.Background(), entity.Category{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return c.ID
}

func mustProduct(t *testing.T, r *repo.ProductRepository, w entity.ProductWrite) entity.Product {
	t.Helper()
	p, err := r.Create(context.Background(), w)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestProductCRUDWithNestedCategory(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewProductRepository(db)
	ctx := context.Background()
	cat := mustCategory(t, db, "Alat Tulis")

	p := mustProduct(t, r, entity.ProductWrite{SKU: "ATK-001", Name: "Pulpen", CategoryID: cat, Price: 5000})
	if p.ID == 0 || p.Category.ID != cat || p.Category.Name != "Alat Tulis" || !p.IsActive || p.Stock != 0 || p.CreatedAt.IsZero() {
		t.Fatalf("created = %+v", p)
	}

	got, err := r.GetByID(ctx, p.ID)
	if err != nil || got.Category.Name != "Alat Tulis" || got.Price != 5000 {
		t.Fatalf("get = %+v, %v", got, err)
	}

	cat2 := mustCategory(t, db, "Kertas")
	up, err := r.Update(ctx, p.ID, entity.ProductWrite{SKU: "ATK-001", Name: "Pulpen Biru", CategoryID: cat2, Price: 6000})
	if err != nil || up.Name != "Pulpen Biru" || up.Category.Name != "Kertas" || !up.IsActive {
		t.Fatalf("update = %+v, %v (is_active omitted must stay true)", up, err)
	}
	up, err = r.Update(ctx, p.ID, entity.ProductWrite{SKU: "ATK-001", Name: "Pulpen Biru", CategoryID: cat2, Price: 6000, IsActive: ptr(false)})
	if err != nil || up.IsActive {
		t.Fatalf("deactivate = %+v, %v", up, err)
	}

	if _, err := r.Update(ctx, 999999, entity.ProductWrite{SKU: "X-1", Name: "x", CategoryID: cat, Price: 1}); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("update missing: %v", err)
	}
	if err := r.Delete(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.GetByID(ctx, p.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("get after delete: %v", err)
	}
	if err := r.Delete(ctx, p.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("delete twice: %v", err)
	}
}

func TestProductConstraints(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewProductRepository(db)
	ctx := context.Background()
	cat := mustCategory(t, db, "Alat Tulis")
	p := mustProduct(t, r, entity.ProductWrite{SKU: "ATK-001", Name: "Pulpen", CategoryID: cat, Price: 5000})

	if _, err := r.Create(ctx, entity.ProductWrite{SKU: "ATK-001", Name: "Lain", CategoryID: cat, Price: 1}); !errors.Is(err, entity.ErrDuplicate) {
		t.Errorf("duplicate sku: %v", err)
	}
	if _, err := r.Create(ctx, entity.ProductWrite{SKU: "ATK-002", Name: "Lain", CategoryID: 999999, Price: 1}); !errors.Is(err, entity.ErrInvalidReference) {
		t.Errorf("missing category on create: %v", err)
	}
	if _, err := r.Update(ctx, p.ID, entity.ProductWrite{SKU: "ATK-001", Name: "x", CategoryID: 999999, Price: 1}); !errors.Is(err, entity.ErrInvalidReference) {
		t.Errorf("missing category on update: %v", err)
	}

	// A product with ledger history cannot be deleted; the category with products cannot either.
	user, err := repo.NewUserRepository(db).CreateWithDefaultRole(ctx, "Gudang", "gudang@example.test", fakeHash)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`UPDATE products SET stock = 5 WHERE id = ?`, p.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO stock_movements (product_id, type, quantity_change, stock_before, stock_after, created_by)
		VALUES (?, 'stock_in', 5, 0, 5, ?)`, p.ID, user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(ctx, p.ID); !errors.Is(err, entity.ErrReferenced) {
		t.Errorf("delete product with movements: %v", err)
	}
	if err := repo.NewCategoryRepository(db).Delete(ctx, cat); !errors.Is(err, entity.ErrReferenced) {
		t.Errorf("delete category with products: %v", err)
	}
}

func TestProductListFiltersSortAndPaginate(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewProductRepository(db)
	ctx := context.Background()
	atk := mustCategory(t, db, "Alat Tulis")
	kertas := mustCategory(t, db, "Kertas")
	mk := func(sku, name string, cat, price, stock int64, active bool) {
		p := mustProduct(t, r, entity.ProductWrite{SKU: sku, Name: name, CategoryID: cat, Price: price, IsActive: &active})
		if err := db.Exec(`UPDATE products SET stock = ? WHERE id = ?`, stock, p.ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	mk("ATK-001", "Pulpen Biru", atk, 5000, 10, true)
	mk("ATK-002", "Pensil 2B", atk, 3000, 0, true)
	mk("KRT-001", "Kertas A4", kertas, 55000, 3, true)
	mk("KRT-002", "Kertas F4 lama", kertas, 60000, 0, false)

	list := func(f entity.ProductFilter) ([]string, int64) {
		t.Helper()
		if f.Page.Limit == 0 {
			f.Page = query.Page{Page: 1, Limit: 10}
		}
		if f.Sort.Column == "" {
			f.Sort = query.Sort{Column: "p.sku"}
		}
		items, total, err := r.List(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		skus := make([]string, len(items))
		for i, p := range items {
			skus[i] = p.SKU
			if p.Category.Name == "" {
				t.Errorf("%s has no nested category", p.SKU)
			}
		}
		return skus, total
	}
	eq := func(name string, got []string, total int64, want ...string) {
		t.Helper()
		if len(got) != len(want) || int(total) != len(want) {
			t.Errorf("%s: got %v (total %d), want %v", name, got, total, want)
			return
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: got %v, want %v", name, got, want)
				return
			}
		}
	}

	g, n := list(entity.ProductFilter{})
	eq("no filter", g, n, "ATK-001", "ATK-002", "KRT-001", "KRT-002")
	g, n = list(entity.ProductFilter{Search: "krt"})
	eq("search sku case-insensitive", g, n, "KRT-001", "KRT-002")
	g, n = list(entity.ProductFilter{Search: "pulpen"})
	eq("search name", g, n, "ATK-001")
	g, n = list(entity.ProductFilter{CategoryID: &atk})
	eq("category", g, n, "ATK-001", "ATK-002")
	g, n = list(entity.ProductFilter{IsActive: ptr(false)})
	eq("inactive", g, n, "KRT-002")
	g, n = list(entity.ProductFilter{MinPrice: ptr(int64(5000)), MaxPrice: ptr(int64(55000))})
	eq("price range inclusive", g, n, "ATK-001", "KRT-001")
	g, n = list(entity.ProductFilter{InStock: ptr(true)})
	eq("in stock", g, n, "ATK-001", "KRT-001")
	g, n = list(entity.ProductFilter{InStock: ptr(false)})
	eq("out of stock", g, n, "ATK-002", "KRT-002")
	g, n = list(entity.ProductFilter{CategoryID: &kertas, MinPrice: ptr(int64(5000)), IsActive: ptr(true), Sort: query.Sort{Column: "p.price", Desc: true}})
	eq("combined", g, n, "KRT-001")
	g, n = list(entity.ProductFilter{Sort: query.Sort{Column: "p.price", Desc: true}})
	eq("sort price desc", g, n, "KRT-002", "KRT-001", "ATK-001", "ATK-002")
	g, n = list(entity.ProductFilter{Search: `'; DROP TABLE products; --`})
	eq("sql injection is inert", g, n)

	items, total, err := r.List(ctx, entity.ProductFilter{Sort: query.Sort{Column: "p.sku"}, Page: query.Page{Page: 2, Limit: 3}})
	if err != nil || total != 4 || len(items) != 1 || items[0].SKU != "KRT-002" {
		t.Errorf("page 2: %d items, total %d, %v", len(items), total, err)
	}
}
