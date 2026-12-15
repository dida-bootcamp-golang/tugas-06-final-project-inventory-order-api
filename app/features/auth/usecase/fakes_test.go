package usecase

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
	"inventory-order-api/internal/security"
)

// fakeUsers is an in-memory UserRepository with error hooks.
type fakeUsers struct {
	mu        sync.Mutex
	byEmail   map[string]entity.AuthUser
	nextID    int64
	createErr error
	findErr   error
	stateErr  error
	// stateHook, if set, replaces GetSecurityState (used to simulate admin changes during login).
	stateHook func(id int64) (entity.SecurityState, error)
}

func newFakeUsers() *fakeUsers { return &fakeUsers{byEmail: map[string]entity.AuthUser{}, nextID: 1} }

func (f *fakeUsers) add(t *testing.T, h PasswordHasher, email, password string, active bool, perms ...string) entity.AuthUser {
	t.Helper()
	hash, err := h.Hash(password)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u := entity.AuthUser{
		User:            entity.User{ID: f.nextID, Name: "Test", Email: email, IsActive: active, Roles: []string{"sales"}, Permissions: perms},
		PasswordHash:    entity.Secret(hash),
		SecurityVersion: 1,
	}
	f.nextID++
	f.byEmail[email] = u
	return u
}

func (f *fakeUsers) update(id int64, fn func(*entity.AuthUser)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, u := range f.byEmail {
		if u.ID == id {
			fn(&u)
			f.byEmail[k] = u
		}
	}
}

func (f *fakeUsers) CreateWithDefaultRole(_ context.Context, name, email, hash string) (entity.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return entity.User{}, f.createErr
	}
	if _, ok := f.byEmail[email]; ok {
		return entity.User{}, entity.ErrDuplicate
	}
	u := entity.AuthUser{
		User: entity.User{ID: f.nextID, Name: name, Email: email, IsActive: true,
			Roles: []string{"viewer"}, Permissions: []string{"category.read", "product.read"}},
		PasswordHash: entity.Secret(hash), SecurityVersion: 1,
	}
	f.nextID++
	f.byEmail[email] = u
	return u.User, nil
}

func (f *fakeUsers) FindAuthByEmail(_ context.Context, email string) (entity.AuthUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.findErr != nil {
		return entity.AuthUser{}, f.findErr
	}
	u, ok := f.byEmail[email]
	if !ok {
		return entity.AuthUser{}, entity.ErrNotFound
	}
	return u, nil
}

func (f *fakeUsers) FindByID(_ context.Context, id int64) (entity.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.findErr != nil {
		return entity.User{}, f.findErr
	}
	for _, u := range f.byEmail {
		if u.ID == id {
			return u.User, nil
		}
	}
	return entity.User{}, entity.ErrNotFound
}

func (f *fakeUsers) GetSecurityState(_ context.Context, id int64) (entity.SecurityState, error) {
	if f.stateHook != nil {
		return f.stateHook(id)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stateErr != nil {
		return entity.SecurityState{}, f.stateErr
	}
	for _, u := range f.byEmail {
		if u.ID == id {
			return entity.SecurityState{IsActive: u.IsActive, Version: u.SecurityVersion}, nil
		}
	}
	return entity.SecurityState{}, entity.ErrNotFound
}

// fakeSessions mirrors the Lua semantics of redisstore.SessionStore.
type fakeSessions struct {
	mu        sync.Mutex
	m         map[int64]entity.Session
	lastTTL   time.Duration
	saveErr   error
	getErr    error
	deleteErr error
	deleted   []string // jti of every DeleteIfJTI call
}

func newFakeSessions() *fakeSessions { return &fakeSessions{m: map[int64]entity.Session{}} }

func (f *fakeSessions) SaveIfNotOlder(_ context.Context, s entity.Session, ttl time.Duration) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveErr != nil {
		return false, f.saveErr
	}
	if cur, ok := f.m[s.UserID]; ok && cur.SecurityVersion > s.SecurityVersion {
		return false, nil
	}
	f.m[s.UserID] = s
	f.lastTTL = ttl
	return true, nil
}

func (f *fakeSessions) Get(_ context.Context, id int64) (entity.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getErr != nil {
		return entity.Session{}, f.getErr
	}
	s, ok := f.m[id]
	if !ok {
		return entity.Session{}, entity.ErrNotFound
	}
	return s, nil
}

func (f *fakeSessions) DeleteIfJTI(_ context.Context, id int64, jti string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, jti)
	if f.deleteErr != nil {
		return false, f.deleteErr
	}
	if cur, ok := f.m[id]; ok && cur.JTI == jti {
		delete(f.m, id)
		return true, nil
	}
	return false, nil
}

func (f *fakeSessions) current(id int64) (entity.Session, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.m[id]
	return s, ok
}

func (f *fakeSessions) put(s entity.Session) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[s.UserID] = s
}

// spyHasher counts dummy comparisons.
type spyHasher struct {
	*security.PasswordHasher
	mu         sync.Mutex
	dummyCalls int
}

func (s *spyHasher) CompareDummy(p string) {
	s.mu.Lock()
	s.dummyCalls++
	s.mu.Unlock()
	s.PasswordHasher.CompareDummy(p)
}

// stubTokens forces a Parse result.
type stubTokens struct {
	TokenManager
	parseErr error
}

func (s stubTokens) Parse(string) (entity.TokenClaims, error) {
	return entity.TokenClaims{}, s.parseErr
}

type env struct {
	uc       *usecase
	users    *fakeUsers
	sessions *fakeSessions
	hasher   *spyHasher
	logs     *bytes.Buffer
}

var testSecret = []byte("0123456789abcdef0123456789abcdef") // test only

func newEnv(t *testing.T) *env {
	t.Helper()
	ph, err := security.NewPasswordHasher(bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	tm, err := security.NewTokenManager(testSecret, "inventory-order-api", "inventory-order-api", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{users: newFakeUsers(), sessions: newFakeSessions(), hasher: &spyHasher{PasswordHasher: ph}, logs: &bytes.Buffer{}}
	log := slog.New(slog.NewJSONHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	e.uc = New(e.users, e.sessions, e.hasher, tm, log).(*usecase)
	return e
}

var errInfra = errors.New("connection refused")

// wantErr asserts the client facing error: code and HTTP status.
func wantErr(t *testing.T, err error, code string, status int) {
	t.Helper()
	if err == nil {
		t.Fatalf("err = nil, want %s", code)
	}
	appErr := apperror.From(err)
	if appErr.Code != code || apperror.HTTPStatus(appErr.Kind) != status {
		t.Fatalf("err = %s/%d (%v), want %s/%d", appErr.Code, apperror.HTTPStatus(appErr.Kind), err, code, status)
	}
}
