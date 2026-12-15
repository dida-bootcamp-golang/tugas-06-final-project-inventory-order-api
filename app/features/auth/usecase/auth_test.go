package usecase

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
	"inventory-order-api/internal/security"
)

var ctx = context.Background()

const pw = "correct-horse-1"

// ---------- Register ----------

func TestRegisterNormalizesAndHashes(t *testing.T) {
	e := newEnv(t)
	u, err := e.uc.Register(ctx, RegisterInput{Name: "  Budi   Santoso ", Email: "  Budi@Example.TEST ", Password: pw})
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "budi@example.test" || u.Name != "Budi Santoso" {
		t.Errorf("not normalized: %q %q", u.Name, u.Email)
	}
	stored, _ := e.users.FindAuthByEmail(ctx, "budi@example.test")
	if stored.PasswordHash.Reveal() == pw || !e.hasher.Compare(stored.PasswordHash.Reveal(), pw) {
		t.Error("password must be stored as a bcrypt hash of the input")
	}
}

func TestRegisterPasswordPolicyInBytes(t *testing.T) {
	cases := map[string]bool{ // password -> accepted
		strings.Repeat("a", 7):  false,
		strings.Repeat("a", 8):  true,
		strings.Repeat("é", 4):  true, // 8 bytes, 4 characters
		strings.Repeat("a", 72): true,
		strings.Repeat("é", 36): true,  // 72 bytes
		strings.Repeat("é", 37): false, // 74 bytes, only 37 characters
		strings.Repeat("a", 73): false,
	}
	for password, ok := range cases {
		e := newEnv(t)
		_, err := e.uc.Register(ctx, RegisterInput{Name: "N", Email: "p@example.test", Password: password})
		if ok && err != nil {
			t.Errorf("%d bytes rejected: %v", len(password), err)
		}
		if !ok {
			wantErr(t, err, "INVALID_PASSWORD", 400)
			if _, findErr := e.users.FindAuthByEmail(ctx, "p@example.test"); findErr == nil {
				t.Errorf("%d bytes: user created despite invalid password", len(password))
			}
		}
	}
}

func TestRegisterErrors(t *testing.T) {
	e := newEnv(t)
	if _, err := e.uc.Register(ctx, RegisterInput{Name: "A", Email: "a@example.test", Password: pw}); err != nil {
		t.Fatal(err)
	}
	_, err := e.uc.Register(ctx, RegisterInput{Name: "B", Email: "A@EXAMPLE.TEST", Password: pw})
	wantErr(t, err, "EMAIL_TAKEN", 409)

	e.users.createErr = errInfra
	_, err = e.uc.Register(ctx, RegisterInput{Name: "C", Email: "c@example.test", Password: pw})
	wantErr(t, err, apperror.CodeInternal, 500)
}

// ---------- Login ----------

func TestLoginSuccessStoresSession(t *testing.T) {
	e := newEnv(t)
	u := e.users.add(t, e.hasher, "sales@example.test", pw, true, "category.read", "order.create")

	res, err := e.uc.Login(ctx, LoginInput{Email: " SALES@example.test ", Password: pw})
	if err != nil {
		t.Fatal(err)
	}
	if res.AccessToken.Reveal() == "" || res.User.ID != u.ID || !slices.Equal(res.User.Permissions, u.Permissions) {
		t.Fatalf("result = %+v", res)
	}
	s, ok := e.sessions.current(u.ID)
	if !ok {
		t.Fatal("no session stored")
	}
	claims, err := e.uc.tokens.Parse(res.AccessToken.Reveal())
	if err != nil {
		t.Fatal(err)
	}
	if s.JTI != claims.JTI || s.Token.Reveal() != res.AccessToken.Reveal() || s.SecurityVersion != 1 ||
		!slices.Equal(s.Permissions, u.Permissions) || !slices.Equal(s.Roles, u.Roles) {
		t.Errorf("session = %+v", s)
	}
	if !s.ExpiresAt.Equal(claims.ExpiresAt) || !res.ExpiresAt.Equal(claims.ExpiresAt) {
		t.Errorf("expiry mismatch: session %v result %v token %v", s.ExpiresAt, res.ExpiresAt, claims.ExpiresAt)
	}
	if e.sessions.lastTTL <= 14*time.Minute || e.sessions.lastTTL > 15*time.Minute {
		t.Errorf("ttl = %v, want aligned with the 15m token", e.sessions.lastTTL)
	}
}

func TestLoginFailuresAreIndistinguishable(t *testing.T) {
	e := newEnv(t)
	e.users.add(t, e.hasher, "known@example.test", pw, true)

	_, unknown := e.uc.Login(ctx, LoginInput{Email: "nobody@example.test", Password: pw})
	if e.hasher.dummyCalls != 1 {
		t.Errorf("unknown email: dummy compare calls = %d, want 1", e.hasher.dummyCalls)
	}
	_, wrong := e.uc.Login(ctx, LoginInput{Email: "known@example.test", Password: "wrong-password"})
	if e.hasher.dummyCalls != 1 {
		t.Errorf("wrong password must use the real hash, dummy calls = %d", e.hasher.dummyCalls)
	}
	wantErr(t, unknown, "INVALID_CREDENTIALS", 401)
	a, b := apperror.From(unknown), apperror.From(wrong)
	if a.Code != b.Code || a.Message != b.Message || a.Kind != b.Kind || !reflect.DeepEqual(a.Details, b.Details) {
		t.Errorf("responses differ:\n unknown %+v\n wrong   %+v", a, b)
	}
	if _, ok := e.sessions.current(1); ok {
		t.Error("failed login created a session")
	}
}

// bcrypt only reads 72 bytes; a longer password with the same prefix must not log in.
func TestLoginRejectsPasswordsLongerThanBcryptLimit(t *testing.T) {
	e := newEnv(t)
	e.users.add(t, e.hasher, "long@example.test", strings.Repeat("a", 72), true)
	_, err := e.uc.Login(ctx, LoginInput{Email: "long@example.test", Password: strings.Repeat("a", 73)})
	wantErr(t, err, "INVALID_CREDENTIALS", 401)
}

func TestLoginDisabledAccount(t *testing.T) {
	e := newEnv(t)
	e.users.add(t, e.hasher, "off@example.test", pw, false)

	_, err := e.uc.Login(ctx, LoginInput{Email: "off@example.test", Password: "wrong-password"})
	wantErr(t, err, "INVALID_CREDENTIALS", 401) // status is not revealed without the right password

	_, err = e.uc.Login(ctx, LoginInput{Email: "off@example.test", Password: pw})
	wantErr(t, err, "ACCOUNT_DISABLED", 403)
	if _, ok := e.sessions.current(1); ok {
		t.Error("disabled account got a session")
	}
}

func TestLoginInfrastructureFailures(t *testing.T) {
	t.Run("database lookup", func(t *testing.T) {
		e := newEnv(t)
		e.users.findErr = errInfra
		_, err := e.uc.Login(ctx, LoginInput{Email: "a@example.test", Password: pw})
		wantErr(t, err, apperror.CodeUnavailable, 503)
	})
	t.Run("redis save", func(t *testing.T) {
		e := newEnv(t)
		e.users.add(t, e.hasher, "a@example.test", pw, true)
		e.sessions.saveErr = errInfra
		res, err := e.uc.Login(ctx, LoginInput{Email: "a@example.test", Password: pw})
		wantErr(t, err, apperror.CodeUnavailable, 503)
		if res.AccessToken != "" {
			t.Error("token returned although the session was not stored")
		}
	})
	t.Run("security state after save", func(t *testing.T) {
		e := newEnv(t)
		u := e.users.add(t, e.hasher, "a@example.test", pw, true)
		e.users.stateErr = errInfra
		_, err := e.uc.Login(ctx, LoginInput{Email: "a@example.test", Password: pw})
		wantErr(t, err, apperror.CodeUnavailable, 503)
		if _, ok := e.sessions.current(u.ID); ok {
			t.Error("session left behind after failed security check")
		}
	})
}

// R5: a login holding an older security version must not overwrite a newer session.
func TestLoginR5StaleLoginDoesNotOverwriteNewerSession(t *testing.T) {
	e := newEnv(t)
	u := e.users.add(t, e.hasher, "a@example.test", pw, true)
	newer := entity.Session{UserID: u.ID, JTI: "newer", Token: "t", SecurityVersion: 2}
	e.sessions.put(newer)

	_, err := e.uc.Login(ctx, LoginInput{Email: "a@example.test", Password: pw}) // user snapshot has version 1
	wantErr(t, err, "LOGIN_RETRY", 409)
	if s, _ := e.sessions.current(u.ID); s.JTI != "newer" {
		t.Errorf("newer session replaced by %q", s.JTI)
	}
}

// R4: security version changes between reading the user and saving the session.
func TestLoginR4VersionChangedDuringLogin(t *testing.T) {
	t.Run("own session is removed", func(t *testing.T) {
		e := newEnv(t)
		u := e.users.add(t, e.hasher, "a@example.test", pw, true)
		e.users.stateHook = func(int64) (entity.SecurityState, error) {
			return entity.SecurityState{IsActive: true, Version: 2}, nil
		}
		_, err := e.uc.Login(ctx, LoginInput{Email: "a@example.test", Password: pw})
		wantErr(t, err, "LOGIN_RETRY", 409)
		if _, ok := e.sessions.current(u.ID); ok {
			t.Error("stale session kept")
		}
	})
	t.Run("cleanup keeps a newer concurrent session", func(t *testing.T) {
		e := newEnv(t)
		u := e.users.add(t, e.hasher, "a@example.test", pw, true)
		e.users.stateHook = func(id int64) (entity.SecurityState, error) {
			// meanwhile another login with the new version stored its session
			e.sessions.put(entity.Session{UserID: id, JTI: "newer", Token: "t", SecurityVersion: 2})
			return entity.SecurityState{IsActive: true, Version: 2}, nil
		}
		_, err := e.uc.Login(ctx, LoginInput{Email: "a@example.test", Password: pw})
		wantErr(t, err, "LOGIN_RETRY", 409)
		if s, ok := e.sessions.current(u.ID); !ok || s.JTI != "newer" {
			t.Errorf("cleanup deleted the newer session: %+v", s)
		}
	})
	t.Run("account disabled during login", func(t *testing.T) {
		e := newEnv(t)
		u := e.users.add(t, e.hasher, "a@example.test", pw, true)
		e.users.stateHook = func(int64) (entity.SecurityState, error) {
			return entity.SecurityState{IsActive: false, Version: 1}, nil
		}
		_, err := e.uc.Login(ctx, LoginInput{Email: "a@example.test", Password: pw})
		if err == nil {
			t.Fatal("login succeeded for an account disabled during login")
		}
		if _, ok := e.sessions.current(u.ID); ok {
			t.Error("session kept for disabled account")
		}
	})
}

// ---------- Verify ----------

func login(t *testing.T, e *env, email string) (string, entity.Principal) {
	t.Helper()
	res, err := e.uc.Login(ctx, LoginInput{Email: email, Password: pw})
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.uc.Verify(ctx, res.AccessToken.Reveal())
	if err != nil {
		t.Fatal(err)
	}
	return res.AccessToken.Reveal(), p
}

func wantRejected(t *testing.T, e *env, token, code string, status int) {
	t.Helper()
	p, err := e.uc.Verify(ctx, token)
	wantErr(t, err, code, status)
	if p.UserID != 0 || p.Permissions != nil || p.SessionID != "" {
		t.Errorf("principal returned together with an error: %+v", p)
	}
}

func TestVerifySuccess(t *testing.T) {
	e := newEnv(t)
	u := e.users.add(t, e.hasher, "a@example.test", pw, true, "category.read", "order.create")
	token, p := login(t, e, "a@example.test")
	claims, _ := e.uc.tokens.Parse(token)
	if p.UserID != u.ID || p.SessionID != claims.JTI || !slices.Equal(p.Permissions, u.Permissions) || !slices.Equal(p.Roles, u.Roles) {
		t.Errorf("principal = %+v", p)
	}
}

func TestVerifyRejectsBadTokens(t *testing.T) {
	e := newEnv(t)
	e.users.add(t, e.hasher, "a@example.test", pw, true)
	token, _ := login(t, e, "a@example.test")

	wantRejected(t, e, "garbage", "UNAUTHORIZED", 401)
	wantRejected(t, e, token[:len(token)-2]+"xx", "UNAUTHORIZED", 401)

	e.uc.tokens = stubTokens{TokenManager: e.uc.tokens, parseErr: security.ErrTokenExpired}
	wantRejected(t, e, token, "TOKEN_EXPIRED", 401)
}

// R1: a second login replaces the first session.
func TestVerifyR1SecondLoginRevokesFirst(t *testing.T) {
	e := newEnv(t)
	e.users.add(t, e.hasher, "a@example.test", pw, true)
	first, _ := login(t, e, "a@example.test")
	second, _ := login(t, e, "a@example.test")
	wantRejected(t, e, first, "SESSION_REVOKED", 401)
	if _, err := e.uc.Verify(ctx, second); err != nil {
		t.Fatalf("second token rejected: %v", err)
	}
}

func TestVerifySessionChecks(t *testing.T) {
	e := newEnv(t)
	u := e.users.add(t, e.hasher, "a@example.test", pw, true)
	token, _ := login(t, e, "a@example.test")
	orig, _ := e.sessions.current(u.ID)

	t.Run("same jti but different stored token", func(t *testing.T) {
		tampered := orig
		tampered.Token = entity.Secret("other.token.value")
		e.sessions.put(tampered)
		wantRejected(t, e, token, "SESSION_REVOKED", 401)
		e.sessions.put(orig)
	})
	t.Run("session missing (logged out or expired in redis)", func(t *testing.T) {
		e.sessions.DeleteIfJTI(ctx, u.ID, orig.JTI)
		wantRejected(t, e, token, "SESSION_REVOKED", 401)
		e.sessions.put(orig)
	})
	t.Run("R6: version bumped but redis delete failed", func(t *testing.T) {
		e.users.update(u.ID, func(a *entity.AuthUser) { a.SecurityVersion = 2 })
		wantRejected(t, e, token, "SESSION_REVOKED", 401)
		e.users.update(u.ID, func(a *entity.AuthUser) { a.SecurityVersion = 1 })
		e.sessions.put(orig) // verify may have cleaned up the stale session (allowed by R8)
	})
	t.Run("R7: account disabled", func(t *testing.T) {
		e.users.update(u.ID, func(a *entity.AuthUser) { a.IsActive = false })
		wantRejected(t, e, token, "SESSION_REVOKED", 401)
		e.users.update(u.ID, func(a *entity.AuthUser) { a.IsActive = true })
		e.sessions.put(orig)
	})
	t.Run("user deleted", func(t *testing.T) {
		e.users.stateHook = func(int64) (entity.SecurityState, error) { return entity.SecurityState{}, entity.ErrNotFound }
		wantRejected(t, e, token, "SESSION_REVOKED", 401)
		e.users.stateHook = nil
		e.sessions.put(orig)
	})
	if _, err := e.uc.Verify(ctx, token); err != nil {
		t.Fatalf("restored session should verify again: %v", err)
	}
}

// Fail closed: infrastructure errors are 503, never an authenticated principal.
func TestVerifyFailsClosed(t *testing.T) {
	e := newEnv(t)
	e.users.add(t, e.hasher, "a@example.test", pw, true)
	token, _ := login(t, e, "a@example.test")

	e.sessions.getErr = errInfra
	wantRejected(t, e, token, apperror.CodeUnavailable, 503)
	e.sessions.getErr = nil

	e.users.stateErr = errInfra
	wantRejected(t, e, token, apperror.CodeUnavailable, 503)
}

// R8: cleanup triggered by verify may only delete the session of the presented token.
func TestVerifyR8NeverDeletesAnotherSession(t *testing.T) {
	e := newEnv(t)
	u := e.users.add(t, e.hasher, "a@example.test", pw, true)
	old, _ := login(t, e, "a@example.test")
	oldClaims, _ := e.uc.tokens.Parse(old)
	_, _ = login(t, e, "a@example.test")
	current, _ := e.sessions.current(u.ID)
	e.users.update(u.ID, func(a *entity.AuthUser) { a.SecurityVersion = 2 })

	_, _ = e.uc.Verify(ctx, old)
	for _, jti := range e.sessions.deleted {
		if jti != oldClaims.JTI && jti != current.JTI {
			t.Errorf("verify deleted an unrelated jti %q", jti)
		}
	}
	if slices.Contains(e.sessions.deleted, current.JTI) && slices.Contains(e.sessions.deleted, oldClaims.JTI) {
		t.Error("verify of the old token must not delete the current session")
	}
}

// R3: concurrent logins of the same user leave exactly one usable token.
func TestR3ConcurrentLogins(t *testing.T) {
	e := newEnv(t)
	e.users.add(t, e.hasher, "a@example.test", pw, true)
	tokens := make([]string, 10)
	var wg sync.WaitGroup
	for i := range tokens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := e.uc.Login(ctx, LoginInput{Email: "a@example.test", Password: pw})
			if err != nil {
				t.Error(err)
				return
			}
			tokens[i] = res.AccessToken.Reveal()
		}()
	}
	wg.Wait()
	valid := 0
	for _, tok := range tokens {
		if _, err := e.uc.Verify(ctx, tok); err == nil {
			valid++
		}
	}
	if valid != 1 {
		t.Errorf("valid tokens = %d, want exactly 1", valid)
	}
}

// ---------- Logout and Me ----------

// R2: an old token cannot log out the newer session.
func TestLogoutOnlyRemovesOwnSession(t *testing.T) {
	e := newEnv(t)
	u := e.users.add(t, e.hasher, "a@example.test", pw, true)
	_, oldP := login(t, e, "a@example.test")
	newToken, newP := login(t, e, "a@example.test")

	if err := e.uc.Logout(ctx, oldP); err != nil {
		t.Fatal(err)
	}
	if _, err := e.uc.Verify(ctx, newToken); err != nil {
		t.Fatalf("old token logged out the new session: %v", err)
	}
	if err := e.uc.Logout(ctx, newP); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.sessions.current(u.ID); ok {
		t.Error("session still present after logout")
	}
	wantRejected(t, e, newToken, "SESSION_REVOKED", 401)

	e.sessions.deleteErr = errInfra
	wantErr(t, e.uc.Logout(ctx, newP), apperror.CodeUnavailable, 503)
}

func TestMe(t *testing.T) {
	e := newEnv(t)
	u := e.users.add(t, e.hasher, "a@example.test", pw, true, "category.read")
	got, err := e.uc.Me(ctx, entity.Principal{UserID: u.ID})
	if err != nil || got.ID != u.ID || got.Email != u.Email {
		t.Fatalf("me = %+v, %v", got, err)
	}
	_, err = e.uc.Me(ctx, entity.Principal{UserID: 999})
	wantErr(t, err, "SESSION_REVOKED", 401)

	e.users.findErr = errInfra // a database outage is not a revoked session
	_, err = e.uc.Me(ctx, entity.Principal{UserID: u.ID})
	wantErr(t, err, apperror.CodeUnavailable, 503)
}

// ---------- Logging ----------

func TestNoSecretsInLogs(t *testing.T) {
	e := newEnv(t)
	e.users.add(t, e.hasher, "a@example.test", pw, true)
	token, _ := login(t, e, "a@example.test")
	_, _ = e.uc.Login(ctx, LoginInput{Email: "a@example.test", Password: "wrong-password"})
	_, _ = e.uc.Verify(ctx, token+"x")

	out := e.logs.String()
	for _, secret := range []string{pw, "wrong-password", token, strings.Split(token, ".")[1]} {
		if strings.Contains(out, secret) {
			t.Errorf("log contains a secret: %q", secret)
		}
	}
}
