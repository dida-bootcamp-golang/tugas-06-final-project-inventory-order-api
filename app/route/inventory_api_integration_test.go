//go:build integration

package route_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"inventory-order-api/internal/testutil"
)

// createProduct makes a category + product through the API as admin and returns the product id.
func (s authServer) createProduct(t *testing.T, admin, sku string, price int) int64 {
	t.Helper()
	var cat struct{ ID int64 }
	_, env := call(t, s.h, "POST", "/api/master/v1/categories", admin, fmt.Sprintf(`{"name":"Kategori %s"}`, sku))
	mustJSON(t, env.Data, &cat)
	env = wantCode(t, s, "POST", "/api/master/v1/products", admin,
		fmt.Sprintf(`{"sku":%q,"name":"Produk %s","category_id":%d,"price":%d}`, sku, sku, cat.ID, price), 201, "SUCCESS")
	var p struct{ ID int64 }
	mustJSON(t, env.Data, &p)
	return p.ID
}

func TestInventoryAPI(t *testing.T) {
	s := newAuthServer(t, authConfig(t), testutil.DB(t), testutil.Redis(t))
	admin, warehouse, sales, viewer := s.loginAs(t, "admin"), s.loginAs(t, "warehouse"), s.loginAs(t, "sales"), s.loginAs(t, "viewer")
	pid := s.createProduct(t, admin, "ATK-001", 5000)
	path := func(op string) string { return fmt.Sprintf("/api/inventory/v1/products/%d/%s", pid, op) }

	env := wantCode(t, s, "POST", path("stock-in"), warehouse, `{"quantity":10,"reason":"PO-001"}`, 201, "SUCCESS")
	for _, want := range []string{`"quantity_change":10`, `"stock_before":0`, `"stock_after":10`, `"created_by":{"id":`, `"name":"Test User"`, `"sku":"ATK-001"`} {
		if !strings.Contains(string(env.Data), want) {
			t.Errorf("stock-in response lacks %s: %s", want, env.Data)
		}
	}
	wantCode(t, s, "POST", path("stock-out"), warehouse, `{"quantity":11,"reason":"rusak"}`, 409, "INSUFFICIENT_STOCK")
	wantCode(t, s, "POST", path("stock-out"), warehouse, `{"quantity":2}`, 400, "VALIDATION_ERROR")
	wantCode(t, s, "POST", path("stock-out"), warehouse, `{"quantity":2,"reason":"rusak"}`, 201, "SUCCESS")
	wantCode(t, s, "POST", path("adjustments"), warehouse, `{"counted_stock":8,"reason":"opname"}`, 422, "NO_STOCK_CHANGE")
	wantCode(t, s, "POST", path("adjustments"), warehouse, `{"counted_stock":0,"reason":"habis"}`, 201, "SUCCESS")
	wantCode(t, s, "POST", path("stock-in"), warehouse, `{"quantity":0}`, 400, "VALIDATION_ERROR")
	wantCode(t, s, "POST", path("stock-in"), warehouse, `{"quantity":5,"created_by":1}`, 400, "VALIDATION_ERROR")
	wantCode(t, s, "POST", "/api/inventory/v1/products/999999/stock-in", warehouse, `{"quantity":1}`, 404, "PRODUCT_NOT_FOUND")

	wantCode(t, s, "POST", path("stock-in"), sales, `{"quantity":1}`, 403, "FORBIDDEN")
	wantCode(t, s, "GET", "/api/inventory/v1/stock-movements", viewer, "", 403, "FORBIDDEN")
	wantCode(t, s, "GET", "/api/inventory/v1/stock-movements", sales, "", 200, "SUCCESS")

	today := time.Now().In(time.FixedZone("WIB", 7*3600)).Format(time.DateOnly)
	env = wantCode(t, s, "GET", fmt.Sprintf("/api/inventory/v1/stock-movements?product_id=%d&type=stock_out&date_from=%s&date_to=%s&sort_order=asc", pid, today, today), warehouse, "", 200, "SUCCESS")
	if !strings.Contains(string(env.Data), `"total_data":1`) {
		t.Errorf("filtered list = %s", env.Data)
	}
	env = wantCode(t, s, "GET", path("stock-movements"), warehouse, "", 200, "SUCCESS")
	if !strings.Contains(string(env.Data), `"total_data":3`) {
		t.Errorf("product history = %s", env.Data)
	}
	wantCode(t, s, "GET", "/api/inventory/v1/stock-movements?type=gift", warehouse, "", 400, "INVALID_QUERY_PARAMETER")
	wantCode(t, s, "GET", "/api/inventory/v1/stock-movements?date_from=2026-13-01", warehouse, "", 400, "INVALID_QUERY_PARAMETER")
	wantCode(t, s, "GET", "/api/inventory/v1/stock-movements?date_from=2026-12-10&date_to=2026-12-01", warehouse, "", 400, "INVALID_QUERY_PARAMETER")
	wantCode(t, s, "GET", "/api/inventory/v1/stock-movements?sort_by=quantity_change", warehouse, "", 400, "INVALID_QUERY_PARAMETER")

	// Product stock is visible but never writable via the product API.
	env = wantCode(t, s, "GET", fmt.Sprintf("/api/master/v1/products/%d", pid), admin, "", 200, "SUCCESS")
	if !strings.Contains(string(env.Data), `"stock":0`) {
		t.Errorf("product = %s", env.Data)
	}
}
