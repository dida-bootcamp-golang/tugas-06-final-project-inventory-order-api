//go:build integration

package route_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestProductAPIFlow(t *testing.T) {
	h := newServer(t)
	const base = "/api/master/v1/products"

	_, env := call(t, h, "POST", "/api/master/v1/categories", "writer", `{"name":"Alat Tulis"}`)
	var cat struct{ ID int64 }
	_ = json.Unmarshal(env.Data, &cat)

	body := func(sku string, price int, extra string) string {
		return fmt.Sprintf(`{"sku":%q,"name":"Pulpen","category_id":%d,"price":%d%s}`, sku, cat.ID, price, extra)
	}
	code, env := call(t, h, "POST", base, "writer", body("ATK-001", 5000, ""))
	if code != 201 {
		t.Fatalf("create: %d %s %s", code, env.Meta.Code, env.Data)
	}
	var p struct {
		ID       int64
		Stock    int64
		IsActive bool `json:"is_active"`
		Category struct {
			ID   int64
			Name string
		}
	}
	_ = json.Unmarshal(env.Data, &p)
	if p.Category.Name != "Alat Tulis" || p.Stock != 0 || !p.IsActive {
		t.Errorf("created = %s", env.Data)
	}

	cases := []struct {
		name, method, path, token, body string
		status                          int
		code                            string
	}{
		{"stock is not writable", "POST", base, "writer", body("ATK-002", 1, `,"stock":100`), 400, "VALIDATION_ERROR"},
		{"lowercase sku", "POST", base, "writer", body("atk-002", 1, ""), 400, "VALIDATION_ERROR"},
		{"short sku", "POST", base, "writer", body("A1", 1, ""), 400, "VALIDATION_ERROR"},
		{"negative price", "POST", base, "writer", body("ATK-002", -1, ""), 400, "VALIDATION_ERROR"},
		{"missing price", "POST", base, "writer", fmt.Sprintf(`{"sku":"ATK-002","name":"x","category_id":%d}`, cat.ID), 400, "VALIDATION_ERROR"},
		{"zero price allowed", "POST", base, "writer", body("ATK-FREE", 0, ""), 201, "SUCCESS"},
		{"unknown category", "POST", base, "writer", `{"sku":"ATK-003","name":"x","category_id":999999,"price":1}`, 422, "CATEGORY_NOT_FOUND"},
		{"duplicate sku", "POST", base, "writer", body("ATK-001", 1, ""), 409, "SKU_TAKEN"},
		{"reader cannot create", "POST", base, "reader", body("ATK-004", 1, ""), 403, "FORBIDDEN"},
		{"no token", "GET", base, "", "", 401, "UNAUTHORIZED"},
		{"reader can list", "GET", base, "reader", "", 200, "SUCCESS"},
		{"combined filters", "GET", base + fmt.Sprintf("?category_id=%d&min_price=1000&max_price=9000&is_active=true&in_stock=false&search=pul&sort_by=price&sort_order=asc&page=1&limit=5", cat.ID), "reader", "", 200, "SUCCESS"},
		{"empty params use defaults", "GET", base + "?search=&sort_by=&page=&limit=&category_id=", "reader", "", 200, "SUCCESS"},
		{"min > max", "GET", base + "?min_price=10&max_price=5", "reader", "", 400, "INVALID_QUERY_PARAMETER"},
		{"bad bool", "GET", base + "?in_stock=maybe", "reader", "", 400, "INVALID_QUERY_PARAMETER"},
		{"bad category id", "GET", base + "?category_id=abc", "reader", "", 400, "INVALID_QUERY_PARAMETER"},
		{"sort by non-allowlisted column", "GET", base + "?sort_by=password_hash", "reader", "", 400, "INVALID_QUERY_PARAMETER"},
		{"sort injection", "GET", base + "?sort_by=price%3B%20DROP%20TABLE%20products", "reader", "", 400, "INVALID_QUERY_PARAMETER"},
		{"get missing", "GET", base + "/999999", "reader", "", 404, "PRODUCT_NOT_FOUND"},
		{"bad id", "GET", base + "/abc", "reader", "", 400, "VALIDATION_ERROR"},
	}
	for _, tc := range cases {
		code, env := call(t, h, tc.method, tc.path, tc.token, tc.body)
		if code != tc.status || env.Meta.Code != tc.code {
			t.Errorf("%s: got %d %s, want %d %s", tc.name, code, env.Meta.Code, tc.status, tc.code)
		}
	}

	code, env = call(t, h, "GET", base+fmt.Sprintf("?category_id=%d&sort_by=price&sort_order=asc", cat.ID), "reader", "")
	if code != 200 || !strings.Contains(string(env.Data), `"total_data":2`) {
		t.Errorf("list = %d %s", code, env.Data)
	}

	code, env = call(t, h, "PUT", fmt.Sprintf("%s/%d", base, p.ID), "writer", body("ATK-001", 7000, `,"is_active":false`))
	if code != 200 || !strings.Contains(string(env.Data), `"is_active":false`) || !strings.Contains(string(env.Data), `"price":7000`) {
		t.Errorf("update = %d %s", code, env.Data)
	}
	if code, _ := call(t, h, "DELETE", fmt.Sprintf("%s/%d", base, p.ID), "writer", ""); code != 200 {
		t.Errorf("delete = %d", code)
	}
	if code, env := call(t, h, "GET", fmt.Sprintf("%s/%d", base, p.ID), "reader", ""); code != 404 || env.Meta.Code != "PRODUCT_NOT_FOUND" {
		t.Errorf("get after delete = %d %s", code, env.Meta.Code)
	}
}
