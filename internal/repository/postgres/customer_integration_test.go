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

func TestCustomerCRUDAndNullableEmail(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewCustomerRepository(db)
	ctx := context.Background()

	a, err := r.Create(ctx, entity.CustomerWrite{Name: "Tanpa Email 1"})
	if err != nil || a.Email != nil || !a.IsActive {
		t.Fatalf("a = %+v, %v", a, err)
	}
	if _, err := r.Create(ctx, entity.CustomerWrite{Name: "Tanpa Email 2"}); err != nil {
		t.Fatalf("second customer without email must be allowed: %v", err)
	}
	if n := countRows(t, db, "SELECT count(*) FROM customers WHERE email IS NULL"); n != 2 {
		t.Errorf("customers with NULL email = %d", n)
	}

	email := "toko@example.test"
	b, err := r.Create(ctx, entity.CustomerWrite{Name: "Toko", Email: &email, IsActive: ptr(false)})
	if err != nil || b.Email == nil || *b.Email != email || b.IsActive {
		t.Fatalf("b = %+v, %v", b, err)
	}
	if _, err := r.Create(ctx, entity.CustomerWrite{Name: "Lain", Email: &email}); !errors.Is(err, entity.ErrDuplicate) {
		t.Errorf("duplicate email: %v", err)
	}

	up, err := r.Update(ctx, b.ID, entity.CustomerWrite{Name: "Toko Baru", Phone: "+628123456789"})
	if err != nil || up.Email != nil || up.Name != "Toko Baru" || up.IsActive {
		t.Fatalf("update (email removed, is_active unchanged) = %+v, %v", up, err)
	}
	if _, err := r.Update(ctx, 999999, entity.CustomerWrite{Name: "x"}); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("update missing: %v", err)
	}

	items, total, err := r.List(ctx, entity.CustomerFilter{Search: "8123", Sort: query.Sort{Column: "name"}, Page: query.Page{Page: 1, Limit: 10}})
	if err != nil || total != 1 || items[0].ID != b.ID {
		t.Errorf("search by phone: %v %d %v", items, total, err)
	}
	_, total, _ = r.List(ctx, entity.CustomerFilter{IsActive: ptr(true), Sort: query.Sort{Column: "name"}, Page: query.Page{Page: 1, Limit: 10}})
	if total != 2 {
		t.Errorf("active customers = %d, want 2", total)
	}

	if err := r.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.GetByID(ctx, a.ID); !errors.Is(err, entity.ErrNotFound) {
		t.Errorf("get deleted: %v", err)
	}
}

func TestCustomerWithOrdersCannotBeDeleted(t *testing.T) {
	db := testutil.DB(t)
	r := repo.NewCustomerRepository(db)
	ctx := context.Background()
	c, _ := r.Create(ctx, entity.CustomerWrite{Name: "Pelanggan"})
	u, err := repo.NewUserRepository(db).CreateWithDefaultRole(ctx, "Sales", "s@example.test", fakeHash)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO orders (customer_id, created_by, total_amount) VALUES (?, ?, 0)`, c.ID, u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(ctx, c.ID); !errors.Is(err, entity.ErrReferenced) {
		t.Errorf("delete with orders: %v", err)
	}
}
