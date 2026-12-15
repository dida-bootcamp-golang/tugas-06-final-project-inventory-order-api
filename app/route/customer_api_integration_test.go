//go:build integration

package route_test

import (
	"fmt"
	"strings"
	"testing"

	"inventory-order-api/internal/testutil"
)

// loginAs registers a user, gives it exactly the given role and returns a real access token.
func (s authServer) loginAs(t *testing.T, role string) string {
	t.Helper()
	email := role + "@example.test"
	s.register(t, email)
	err := s.db.Exec(`DELETE FROM user_roles WHERE user_id = (SELECT id FROM users WHERE email = ?)`, email).Error
	if err == nil {
		err = s.db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT u.id, r.id FROM users u, roles r WHERE u.email = ? AND r.code = ?`, email, role).Error
	}
	if err != nil {
		t.Fatal(err)
	}
	return s.login(t, email).AccessToken
}

func TestCustomerAPIPermissionsAndRules(t *testing.T) {
	s := newAuthServer(t, authConfig(t), testutil.DB(t), testutil.Redis(t))
	viewer, sales, admin := s.loginAs(t, "viewer"), s.loginAs(t, "sales"), s.loginAs(t, "admin")
	const base = "/api/master/v1/customers"

	wantCode(t, s, "GET", base, viewer, "", 403, "FORBIDDEN")
	wantCode(t, s, "POST", base, viewer, `{"name":"x"}`, 403, "FORBIDDEN")

	env := wantCode(t, s, "POST", base, sales, `{"name":"Tanpa Email","email":""}`, 201, "SUCCESS")
	if !strings.Contains(string(env.Data), `"email":null`) {
		t.Errorf("empty email must be stored as null: %s", env.Data)
	}
	wantCode(t, s, "POST", base, sales, `{"name":"Tanpa Email 2"}`, 201, "SUCCESS")
	env = wantCode(t, s, "POST", base, sales, `{"name":"Toko Maju","email":"Toko@Example.TEST","phone":"+628123456789"}`, 201, "SUCCESS")
	var c struct{ ID int64 }
	mustJSON(t, env.Data, &c)
	if !strings.Contains(string(env.Data), `"email":"toko@example.test"`) {
		t.Errorf("email not normalized: %s", env.Data)
	}
	wantCode(t, s, "POST", base, sales, `{"name":"Lain","email":"toko@example.test"}`, 409, "CUSTOMER_EMAIL_TAKEN")
	wantCode(t, s, "POST", base, sales, `{"name":"x","phone":"08-123"}`, 400, "VALIDATION_ERROR")
	wantCode(t, s, "POST", base, sales, `{"name":"x","email":"not-an-email"}`, 400, "VALIDATION_ERROR")
	wantCode(t, s, "GET", base+"?search=toko&is_active=true&sort_by=name&sort_order=asc", sales, "", 200, "SUCCESS")
	wantCode(t, s, "GET", base+"?sort_by=email", sales, "", 400, "INVALID_QUERY_PARAMETER")
	wantCode(t, s, "PUT", fmt.Sprintf("%s/%d", base, c.ID), sales, `{"name":"Toko Maju","is_active":false}`, 200, "SUCCESS")

	wantCode(t, s, "DELETE", fmt.Sprintf("%s/%d", base, c.ID), sales, "", 403, "FORBIDDEN")
	wantCode(t, s, "DELETE", fmt.Sprintf("%s/%d", base, c.ID), admin, "", 200, "SUCCESS")
	wantCode(t, s, "GET", fmt.Sprintf("%s/%d", base, c.ID), admin, "", 404, "CUSTOMER_NOT_FOUND")
}
