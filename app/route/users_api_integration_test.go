//go:build integration

package route_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"inventory-order-api/internal/testutil"
)

func (s authServer) userID(t *testing.T, email string) int64 {
	t.Helper()
	var id int64
	if err := s.db.Raw(`SELECT id FROM users WHERE email = ?`, email).Scan(&id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

func TestProfileAndPasswordChange(t *testing.T) {
	s := newAuthServer(t, authConfig(t), testutil.DB(t), testutil.Redis(t))
	s.register(t, "a@example.test")
	s.register(t, "b@example.test")
	token := s.login(t, "a@example.test").AccessToken
	const base = "/api/users/v1/profile"

	env := wantCode(t, s, "GET", base, token, "", 200, "SUCCESS")
	if !strings.Contains(string(env.Data), `"email":"a@example.test"`) {
		t.Errorf("profile = %s", env.Data)
	}
	wantCode(t, s, "PUT", base, token, `{"name":"A","email":"b@example.test"}`, 409, "EMAIL_TAKEN")
	wantCode(t, s, "PUT", base, token, `{"name":"A","email":"a@example.test","roles":["admin"]}`, 400, "VALIDATION_ERROR")
	env = wantCode(t, s, "PUT", base, token, `{"name":"  Nama   Baru ","email":"A2@Example.TEST"}`, 200, "SUCCESS")
	if !strings.Contains(string(env.Data), `"name":"Nama Baru"`) || !strings.Contains(string(env.Data), `"email":"a2@example.test"`) {
		t.Errorf("updated profile = %s", env.Data)
	}

	wantCode(t, s, "PUT", base+"/password", token, `{"current_password":"wrong-password","new_password":"another-Pass#2"}`, 422, "INVALID_CURRENT_PASSWORD")
	wantCode(t, s, "PUT", base+"/password", token, `{"current_password":"`+testPassword+`","new_password":"short"}`, 400, "INVALID_PASSWORD")
	wantCode(t, s, "PUT", base+"/password", token, `{"current_password":"`+testPassword+`","new_password":"another-Pass#2"}`, 200, "SUCCESS")
	wantCode(t, s, "GET", base, token, "", 401, "SESSION_REVOKED")
	wantCode(t, s, "POST", "/api/auth/v1/login", "", `{"email":"a2@example.test","password":"`+testPassword+`"}`, 401, "INVALID_CREDENTIALS")
	wantCode(t, s, "POST", "/api/auth/v1/login", "", `{"email":"a2@example.test","password":"another-Pass#2"}`, 200, "SUCCESS")
	if strings.Contains(s.logs.String(), "another-Pass#2") {
		t.Error("new password in logs")
	}
}

func TestRoleChangesRevokeSessions(t *testing.T) {
	s := newAuthServer(t, authConfig(t), testutil.DB(t), testutil.Redis(t))
	admin := s.loginAs(t, "admin")
	sales := s.loginAs(t, "sales")
	salesID := s.userID(t, "sales@example.test")
	s.register(t, "sales2@example.test")
	sales2ID := s.userID(t, "sales2@example.test")
	wantCode(t, s, "PUT", fmt.Sprintf("/api/users/v1/users/%d/roles", sales2ID), admin, `{"role_codes":["sales"]}`, 200, "SUCCESS")
	sales2 := s.login(t, "sales2@example.test").AccessToken

	wantCode(t, s, "GET", "/api/users/v1/users", sales, "", 403, "FORBIDDEN")
	env := wantCode(t, s, "GET", "/api/users/v1/users?role=sales&is_active=true&sort_by=email&sort_order=asc", admin, "", 200, "SUCCESS")
	if !strings.Contains(string(env.Data), `"total_data":2`) {
		t.Errorf("users with role sales = %s", env.Data)
	}
	wantCode(t, s, "GET", "/api/users/v1/users?sort_by=password_hash", admin, "", 400, "INVALID_QUERY_PARAMETER")

	// Revoking order.create from the sales role invalidates every sales session at once.
	var salesRole int64
	s.db.Raw(`SELECT id FROM roles WHERE code = 'sales'`).Scan(&salesRole)
	perms := `{"permission_codes":["category.read","product.read","customer.read","customer.write","inventory.read","order.read","order.complete"]}`
	env = wantCode(t, s, "PUT", fmt.Sprintf("/api/users/v1/roles/%d/permissions", salesRole), admin, perms, 200, "SUCCESS")
	if strings.Contains(string(env.Data), "order.create") {
		t.Errorf("role = %s", env.Data)
	}
	wantCode(t, s, "GET", "/api/auth/v1/me", sales, "", 401, "SESSION_REVOKED")
	wantCode(t, s, "GET", "/api/auth/v1/me", sales2, "", 401, "SESSION_REVOKED")
	wantCode(t, s, "GET", "/api/auth/v1/me", admin, "", 200, "SUCCESS")
	again := s.login(t, "sales@example.test")
	for _, p := range again.User.Permissions {
		if p == "order.create" {
			t.Error("re-login still has order.create")
		}
	}
	wantCode(t, s, "PUT", fmt.Sprintf("/api/users/v1/roles/%d/permissions", salesRole), admin, `{"permission_codes":["order.fly"]}`, 422, "UNKNOWN_CODE")
	var adminRole int64
	s.db.Raw(`SELECT id FROM roles WHERE code = 'admin'`).Scan(&adminRole)
	wantCode(t, s, "PUT", fmt.Sprintf("/api/users/v1/roles/%d/permissions", adminRole), admin, `{"permission_codes":[]}`, 422, "ADMIN_ROLE_LOCKED")
	wantCode(t, s, "PUT", "/api/users/v1/roles/999999/permissions", admin, `{"permission_codes":[]}`, 404, "ROLE_NOT_FOUND")

	// Removing the sales role from a user kills that user's session.
	wantCode(t, s, "PUT", fmt.Sprintf("/api/users/v1/users/%d/roles", salesID), admin, `{"role_codes":["viewer"]}`, 200, "SUCCESS")
	wantCode(t, s, "GET", "/api/auth/v1/me", again.AccessToken, "", 401, "SESSION_REVOKED")
	wantCode(t, s, "PUT", fmt.Sprintf("/api/users/v1/users/%d/roles", salesID), admin, `{"role_codes":["superuser"]}`, 422, "UNKNOWN_CODE")
	wantCode(t, s, "PUT", fmt.Sprintf("/api/users/v1/users/%d/roles", salesID), admin, `{"role_codes":[]}`, 400, "VALIDATION_ERROR")

	// Deactivation kills the session and blocks login.
	viewer := s.login(t, "sales@example.test").AccessToken
	wantCode(t, s, "PATCH", fmt.Sprintf("/api/users/v1/users/%d/status", salesID), admin, `{"is_active":false}`, 200, "SUCCESS")
	wantCode(t, s, "GET", "/api/auth/v1/me", viewer, "", 401, "SESSION_REVOKED")
	wantCode(t, s, "POST", "/api/auth/v1/login", "", `{"email":"sales@example.test","password":"`+testPassword+`"}`, 403, "ACCOUNT_DISABLED")
	wantCode(t, s, "PATCH", fmt.Sprintf("/api/users/v1/users/%d/status", salesID), admin, `{}`, 400, "VALIDATION_ERROR")
	wantCode(t, s, "PATCH", "/api/users/v1/users/999999/status", admin, `{"is_active":false}`, 404, "USER_NOT_FOUND")
}

func TestLastAdminIsProtected(t *testing.T) {
	s := newAuthServer(t, authConfig(t), testutil.DB(t), testutil.Redis(t))
	admin := s.loginAs(t, "admin")
	adminID := s.userID(t, "admin@example.test")

	wantCode(t, s, "PATCH", fmt.Sprintf("/api/users/v1/users/%d/status", adminID), admin, `{"is_active":false}`, 422, "CANNOT_DEACTIVATE_SELF")
	wantCode(t, s, "PUT", fmt.Sprintf("/api/users/v1/users/%d/roles", adminID), admin, `{"role_codes":["viewer"]}`, 422, "LAST_ADMIN")
	wantCode(t, s, "GET", "/api/auth/v1/me", admin, "", 200, "SUCCESS") // rolled back: version not bumped

	// Two admins removing each other's admin role at the same time: exactly one may succeed.
	s.register(t, "admin2@example.test")
	admin2ID := s.userID(t, "admin2@example.test")
	wantCode(t, s, "PUT", fmt.Sprintf("/api/users/v1/users/%d/roles", admin2ID), admin, `{"role_codes":["admin"]}`, 200, "SUCCESS")
	admin2 := s.login(t, "admin2@example.test").AccessToken

	var wg sync.WaitGroup
	results := make([]int, 2)
	for i, pair := range [][2]any{{admin, admin2ID}, {admin2, adminID}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], _ = call(t, s.h, "PUT", fmt.Sprintf("/api/users/v1/users/%d/roles", pair[1]), pair[0].(string), `{"role_codes":["viewer"]}`)
		}()
	}
	wg.Wait()
	okCount, lastAdmin, revoked := 0, 0, 0
	for _, code := range results {
		switch code {
		case 200:
			okCount++
		case 422:
			lastAdmin++
		case 401: // the loser's own session was already revoked by the winner
			revoked++
		}
	}
	var admins int64
	s.db.Raw(`SELECT count(*) FROM users u JOIN user_roles ur ON ur.user_id = u.id JOIN roles r ON r.id = ur.role_id
		WHERE r.code = 'admin' AND u.is_active`).Scan(&admins)
	if okCount != 1 || lastAdmin+revoked != 1 || admins != 1 {
		t.Fatalf("results %v: ok=%d, active admins=%d; want exactly one success and one admin left", results, okCount, admins)
	}
}
