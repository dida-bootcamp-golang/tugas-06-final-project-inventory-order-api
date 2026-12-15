//go:build integration

package route_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"inventory-order-api/internal/testutil"
)

func TestOrderAPI(t *testing.T) {
	s := newAuthServer(t, authConfig(t), testutil.DB(t), testutil.Redis(t))
	admin, sales, warehouse, viewer := s.loginAs(t, "admin"), s.loginAs(t, "sales"), s.loginAs(t, "warehouse"), s.loginAs(t, "viewer")
	pid := s.createProduct(t, admin, "ATK-001", 5000)
	wantCode(t, s, "POST", fmt.Sprintf("/api/inventory/v1/products/%d/stock-in", pid), warehouse, `{"quantity":5}`, 201, "SUCCESS")
	env := wantCode(t, s, "POST", "/api/master/v1/customers", sales, `{"name":"Toko Maju"}`, 201, "SUCCESS")
	var cust struct{ ID int64 }
	mustJSON(t, env.Data, &cust)
	const base = "/api/sales/v1/orders"
	body := func(items string) string {
		return fmt.Sprintf(`{"customer_id":%d,"notes":"kirim pagi","items":[%s]}`, cust.ID, items)
	}
	item := fmt.Sprintf(`{"product_id":%d,"quantity":2}`, pid)

	env = wantCode(t, s, "POST", base, sales, body(item), 201, "SUCCESS")
	var o struct {
		ID          int64  `json:"id"`
		OrderNumber string `json:"order_number"`
		TotalAmount int64  `json:"total_amount"`
		Customer    struct{ Name string }
		Items       []struct {
			UnitPrice int64 `json:"unit_price"`
			Product   struct {
				SKU      string
				Category struct{ Name string }
			}
		}
		StatusHistory []struct {
			ToStatus  string                `json:"to_status"`
			ChangedBy struct{ Name string } `json:"changed_by"`
		} `json:"status_history"`
	}
	mustJSON(t, env.Data, &o)
	if o.TotalAmount != 10000 || o.Customer.Name != "Toko Maju" || len(o.Items) != 1 || o.Items[0].Product.Category.Name == "" ||
		len(o.StatusHistory) != 1 || o.StatusHistory[0].ChangedBy.Name == "" || !strings.HasPrefix(o.OrderNumber, "SO-") {
		t.Fatalf("detail = %s", env.Data)
	}
	if strings.Contains(string(env.Data), "password") {
		t.Fatalf("nested user leaks credential fields: %s", env.Data)
	}

	bad := []struct{ name, body, code string }{
		{"price in body", body(fmt.Sprintf(`{"product_id":%d,"quantity":1,"unit_price":1}`, pid)), "VALIDATION_ERROR"},
		{"total in body", fmt.Sprintf(`{"customer_id":%d,"total_amount":1,"items":[%s]}`, cust.ID, item), "VALIDATION_ERROR"},
		{"no items", body(""), "VALIDATION_ERROR"},
		{"duplicate product", body(item + "," + item), "VALIDATION_ERROR"},
		{"quantity 0", body(fmt.Sprintf(`{"product_id":%d,"quantity":0}`, pid)), "VALIDATION_ERROR"},
		{"quantity > 1000", body(fmt.Sprintf(`{"product_id":%d,"quantity":1001}`, pid)), "VALIDATION_ERROR"},
	}
	for _, b := range bad {
		if code, env := call(t, s.h, "POST", base, sales, b.body); code != 400 || env.Meta.Code != b.code {
			t.Errorf("%s: %d %s", b.name, code, env.Meta.Code)
		}
	}
	env = wantCode(t, s, "POST", base, sales, body(fmt.Sprintf(`{"product_id":%d,"quantity":4}`, pid)), 409, "INSUFFICIENT_STOCK")
	if env.Meta.Error == nil || len(env.Meta.Error.Details) != 1 {
		t.Errorf("insufficient stock should name the line: %+v", env.Meta.Error)
	}
	wantCode(t, s, "POST", base, sales, fmt.Sprintf(`{"customer_id":999999,"items":[%s]}`, item), 422, "CUSTOMER_NOT_FOUND")

	wantCode(t, s, "POST", base, viewer, body(item), 403, "FORBIDDEN")
	wantCode(t, s, "POST", base, warehouse, body(item), 403, "FORBIDDEN")
	wantCode(t, s, "GET", base, viewer, "", 403, "FORBIDDEN")

	today := time.Now().In(time.FixedZone("WIB", 7*3600)).Format(time.DateOnly)
	env = wantCode(t, s, "GET", base+"?status=confirmed&search=toko&date_from="+today+"&date_to="+today+"&sort_by=total_amount&sort_order=asc", warehouse, "", 200, "SUCCESS")
	if !strings.Contains(string(env.Data), `"total_data":1`) || !strings.Contains(string(env.Data), `"customer":{"id"`) {
		t.Errorf("list = %s", env.Data)
	}
	wantCode(t, s, "GET", base+"?status=shipped", sales, "", 400, "INVALID_QUERY_PARAMETER")
	wantCode(t, s, "GET", base+"?sort_by=customer_id", sales, "", 400, "INVALID_QUERY_PARAMETER")
	wantCode(t, s, "GET", fmt.Sprintf("%s/%d", base, o.ID), sales, "", 200, "SUCCESS")
	wantCode(t, s, "GET", base+"/999999", sales, "", 404, "ORDER_NOT_FOUND")

	// sales may complete but not cancel; admin may cancel. Cancel needs a reason.
	env = wantCode(t, s, "POST", base, sales, body(item), 201, "SUCCESS")
	var second struct{ ID int64 }
	mustJSON(t, env.Data, &second)
	wantCode(t, s, "POST", fmt.Sprintf("%s/%d/cancel", base, second.ID), sales, `{"reason":"x"}`, 403, "FORBIDDEN")
	wantCode(t, s, "POST", fmt.Sprintf("%s/%d/cancel", base, second.ID), admin, `{}`, 400, "VALIDATION_ERROR")
	env = wantCode(t, s, "POST", fmt.Sprintf("%s/%d/cancel", base, second.ID), admin, `{"reason":"batal"}`, 200, "SUCCESS")
	var cancelled map[string]any
	_ = json.Unmarshal(env.Data, &cancelled)
	if cancelled["status"] != "cancelled" || cancelled["cancelled_at"] == nil {
		t.Errorf("cancel = %s", env.Data)
	}
	wantCode(t, s, "POST", fmt.Sprintf("%s/%d/cancel", base, second.ID), admin, `{"reason":"lagi"}`, 409, "INVALID_ORDER_STATE")
	wantCode(t, s, "POST", fmt.Sprintf("%s/%d/complete", base, o.ID), sales, "", 200, "SUCCESS")
	wantCode(t, s, "POST", fmt.Sprintf("%s/%d/cancel", base, o.ID), admin, `{"reason":"telat"}`, 409, "INVALID_ORDER_STATE")

	env = wantCode(t, s, "GET", fmt.Sprintf("/api/master/v1/products/%d", pid), admin, "", 200, "SUCCESS")
	if !strings.Contains(string(env.Data), `"stock":3`) {
		t.Errorf("stock after one completed (2) and one cancelled order = %s", env.Data)
	}
}
