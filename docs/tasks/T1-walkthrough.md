# T1 Walkthrough: Auth dan sesi Redis

> **Status 2026-12-16:** komponen 1–3 sudah diimplementasikan saat pair-programming (lihat `CONTRIBUTION-LOG.md`). Kode sebenarnya ada di `internal/entity/{secret,user,session}.go` dan `internal/security/{password,jwt}.go`. Perbedaan dari draf di bawah:
> - `Secret` juga mengimplementasikan `Format`, karena tanpa itu `%d` membocorkan isinya (dibuktikan dengan test), dan `MarshalText`.
> - `NewPasswordHasher` menolak cost di luar 4–31, karena bcrypt diam-diam mengganti cost yang terlalu kecil dengan default.
> - `NewTokenManager` mengembalikan error untuk secret < 32 byte, dan `Parse` juga memakai `WithStrictDecoding`.
> - `api.Success` sekarang melakukan marshal sebelum menulis status. Sebelumnya Gin mengirim 200 dengan body kosong jika marshal gagal.

Kerjakan dari bawah ke atas. Setiap komponen bisa di-test tanpa menunggu komponen sesudahnya.

| # | Komponen | File | Test | Infra |
|---|---|---|---|---|
| 1 | Entity auth + `Secret` | `internal/entity/{secret,user,session}.go` | unit | – |
| 2 | Password hasher | `internal/security/password.go` | unit | – |
| 3 | JWT token manager | `internal/security/jwt.go` | unit | – |
| 4 | Model + UserRepository | `internal/model/postgres/user.go`, `internal/repository/postgres/user.go` | integration | Postgres |
| 5 | SessionStore | `internal/repository/redisstore/session.go` | integration | Redis DB 15 |
| 6 | Auth usecase | `app/features/auth/usecase/{index,auth,verify}.go` | unit (fake) | – |
| 7 | DTO, handler, route, wiring | `app/features/auth/{dto,handler}`, `app/route/auth.go`, `app/route/route.go`, `main.go` | integration HTTP | keduanya |
| 8 | Verifikasi ke infrastruktur asli | `scripts/` (disiapkan Claude), `docs/TESTING.md` | manual + script | keduanya |

Setelah setiap komponen: `gofmt -w . && go vet ./... && make test` (komponen 4+ juga `make test-integration`), lalu commit.

---

## Komponen 1: Entity auth

**Tanggung jawab:** kosakata domain untuk auth. Tidak ada tag JSON/GORM, tidak meng-import framework.

**Pola Category:** `internal/entity/category.go` adalah struct polos. Repository memetakan model GORM ke struct itu (`toCategoryEntity`), dan handler memetakannya ke DTO (`NewCategoryResponse`). Auth mengikuti pola yang sama dengan satu tambahan: ada data rahasia yang **tidak boleh** sampai ke response atau log.

### `internal/entity/secret.go`

```go
package entity

import "log/slog"

// Secret holds sensitive text such as password hashes and tokens. It prints as [REDACTED]
// through fmt, encoding/json and log/slog, so generic serialization cannot leak it.
// Call Reveal only where the raw value is required (bcrypt compare, Redis write).
type Secret string

const redacted = "[REDACTED]"

func (s Secret) Reveal() string             { return string(s) }
func (Secret) String() string               { return redacted }
func (Secret) GoString() string             { return redacted }
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }
func (Secret) LogValue() slog.Value         { return slog.StringValue(redacted) }
```

### `internal/entity/user.go` dan `session.go`: kontrak

```go
// User is safe to return to handlers.
type User struct {
	ID          int64
	Name        string
	Email       string
	IsActive    bool
	Roles       []string // role codes, sorted
	Permissions []string // DISTINCT permission codes from all roles, sorted
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// AuthUser is only for the login flow. It must never reach a response.
type AuthUser struct {
	User
	PasswordHash    Secret
	SecurityVersion int64
}

type SecurityState struct {
	IsActive bool
	Version  int64
}

type Session struct {
	UserID          int64
	JTI             string
	Token           Secret
	SecurityVersion int64
	Roles           []string
	Permissions     []string
	IssuedAt        time.Time
	ExpiresAt       time.Time
}

type TokenClaims struct {
	UserID    int64
	JTI       string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

var ErrNotSerializable = errors.New("entity contains credentials and must not be serialized")
```

Tambahkan `MarshalJSON` yang **mengembalikan `ErrNotSerializable`** pada `AuthUser` dan `Session`. Jika suatu saat ada yang menulis `api.OK(c, "...", authUser)`, response akan gagal di test, bukan membocorkan hash. Redis store tetap bisa menyimpan sesi karena memakai struct penyimpanannya sendiri (komponen 5), sama seperti repository memakai model GORM.

**Pertanyaan untuk dipahami sebelum lanjut:** kenapa `Session` menyimpan `Roles` dan `Permissions`, padahal middleware tetap membaca DB? (Jawaban: DB hanya dicek untuk `is_active` + `security_version` dengan satu query PK. Permission diambil dari sesi; sesi itu valid selama versinya sama.)

### Test: `internal/entity/secret_test.go`

```go
package entity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const raw = "$2a$12$super.secret.hash"

func TestSecretIsRedactedEverywhere(t *testing.T) {
	s := Secret(raw)
	if s.Reveal() != raw {
		t.Fatal("Reveal must return the raw value")
	}

	type holder struct{ Hash Secret }
	b, _ := json.Marshal(holder{s})
	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("x", "hash", s, "holder", holder{s})

	for name, out := range map[string]string{
		"json":     string(b),
		"fmt %v":   fmt.Sprintf("%v", holder{s}),
		"fmt %+v":  fmt.Sprintf("%+v", holder{s}),
		"fmt %#v":  fmt.Sprintf("%#v", holder{s}),
		"fmt %s":   fmt.Sprintf("%s", s),
		"slog":     buf.String(),
	} {
		if strings.Contains(out, "super.secret") || !strings.Contains(out, "[REDACTED]") {
			t.Errorf("%s leaked or did not redact: %s", name, out)
		}
	}
}

func TestCredentialEntitiesRefuseJSON(t *testing.T) {
	for name, v := range map[string]any{
		"AuthUser": AuthUser{User: User{ID: 1}, PasswordHash: raw},
		"Session":  Session{UserID: 1, Token: "jwt"},
	} {
		if _, err := json.Marshal(v); !errors.Is(err, ErrNotSerializable) {
			t.Errorf("%s: json.Marshal err = %v, want ErrNotSerializable", name, err)
		}
	}
}
```

---

## Komponen 2: Password hasher

**File:** `internal/security/password.go`. Paket `security` berisi *technical service*. Usecase memakainya lewat interface `PasswordHasher` yang didefinisikan di paket usecase, jadi usecase tidak bergantung ke bcrypt.

**Pola Category:** sama seperti `CategoryRepository` yang memenuhi interface `usecase.Repository` tanpa usecase tahu soal GORM.

### Kontrak

```go
type PasswordHasher struct { /* cost int; dummyHash []byte */ }

func NewPasswordHasher(cost int) (*PasswordHasher, error) // precomputes dummyHash once
func (h *PasswordHasher) Hash(password string) (string, error)
func (h *PasswordHasher) Compare(hash, password string) bool
func (h *PasswordHasher) CompareDummy(password string)     // same cost as a real compare, result ignored
```

### Panduan

- `bcrypt.GenerateFromPassword([]byte(password), cost)` sudah menambahkan salt acak. Jangan membuat salt sendiri.
- bcrypt hanya membaca 72 **byte** pertama. `x/crypto/bcrypt` mengembalikan `bcrypt.ErrPasswordTooLong` untuk input lebih dari 72 byte; teruskan error itu (jangan dipotong diam-diam).
- Panjang dihitung dalam byte: `len("é")` = 2. Tag validator `max=72` menghitung *rune*, jadi batas byte harus dicek di usecase (komponen 6): `len(password) < 8 || len(password) > 72` → 400 `INVALID_PASSWORD`.
- `dummyHash`: hash dari string acak (mis. `uuid.NewString()`) dengan cost yang sama, dibuat sekali di constructor. `CompareDummy` memanggil `bcrypt.CompareHashAndPassword(h.dummyHash, ...)` supaya login dengan email yang tidak terdaftar butuh waktu yang sama dengan email yang ada.
- `Compare` mengembalikan `false` untuk hash yang rusak; jangan panic.

### Test: `internal/security/password_test.go`

```go
package security

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func newHasher(t *testing.T) *PasswordHasher {
	t.Helper()
	h, err := NewPasswordHasher(bcrypt.MinCost) // fast in tests; production cost comes from config
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHashAndCompare(t *testing.T) {
	h := newHasher(t)
	hash, err := h.Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "correct horse" || !strings.HasPrefix(hash, "$2") {
		t.Fatalf("not a bcrypt hash: %q", hash)
	}
	if !h.Compare(hash, "correct horse") {
		t.Error("correct password rejected")
	}
	if h.Compare(hash, "correct horsf") || h.Compare(hash, "") {
		t.Error("wrong password accepted")
	}
	again, _ := h.Hash("correct horse")
	if again == hash {
		t.Error("two hashes of the same password must differ (salt)")
	}
}

func TestPasswordLengthIsMeasuredInBytes(t *testing.T) {
	h := newHasher(t)
	if _, err := h.Hash(strings.Repeat("a", 72)); err != nil {
		t.Errorf("72 bytes should hash: %v", err)
	}
	if _, err := h.Hash(strings.Repeat("é", 36)); err != nil { // 72 bytes, 36 runes
		t.Errorf("72 multibyte bytes should hash: %v", err)
	}
	for _, pw := range []string{strings.Repeat("a", 73), strings.Repeat("é", 37)} {
		if _, err := h.Hash(pw); !errors.Is(err, bcrypt.ErrPasswordTooLong) {
			t.Errorf("%d bytes: err = %v, want ErrPasswordTooLong", len(pw), err)
		}
	}
}

func TestCompareNeverPanics(t *testing.T) {
	h := newHasher(t)
	for _, bad := range []string{"", "not-a-hash", "$2a$10$short"} {
		if h.Compare(bad, "x") {
			t.Errorf("garbage hash %q accepted", bad)
		}
	}
	h.CompareDummy("anything") // must not panic
}
```

---

## Komponen 3: JWT token manager

**File:** `internal/security/jwt.go`. Dependency: `go get github.com/golang-jwt/jwt/v5@v5.4.0`.

### Kontrak

```go
var (
	ErrTokenExpired = errors.New("token expired")
	ErrTokenInvalid = errors.New("token invalid")
)

func NewTokenManager(secret []byte, issuer, audience string, ttl time.Duration) (*TokenManager, error) // rejects secret < 32 bytes
func (m *TokenManager) Issue(userID int64) (string, entity.TokenClaims, error)
func (m *TokenManager) Parse(token string) (entity.TokenClaims, error) // only ErrTokenExpired or ErrTokenInvalid
```

### Panduan

- Claims: `jwt.RegisteredClaims{Subject: strconv.FormatInt(id,10), ID: uuid v7, Issuer, Audience: jwt.ClaimStrings{aud}, IssuedAt, NotBefore, ExpiresAt}`. Role/permission **tidak** dimasukkan ke JWT.
- Parse:
  ```go
  var c jwt.RegisteredClaims
  _, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return m.secret, nil },
      jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
      jwt.WithIssuer(m.issuer), jwt.WithAudience(m.audience),
      jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithLeeway(5*time.Second))
  if errors.Is(err, jwt.ErrTokenExpired) { return ..., ErrTokenExpired }
  ```
- Setelah parse berhasil, tetap validasi sendiri: `Subject` harus angka > 0 dan `ID` (jti) tidak kosong. Kalau tidak → `ErrTokenInvalid`.
- Jangan sertakan pesan error library ke client. Usecase hanya melihat dua sentinel di atas.
- Untuk test, tambahkan field `now func() time.Time` dan setel `jwt.WithTimeFunc(m.now)`.

### Test yang wajib ada

| Kasus | Harapan |
|---|---|
| Issue lalu Parse | claims sama; `ExpiresAt - IssuedAt == ttl` |
| token `alg: none` (`jwt.SigningMethodNone`, `jwt.UnsafeAllowNoneSignatureType`) | `ErrTokenInvalid` |
| ditandatangani HS512 dengan secret yang sama | `ErrTokenInvalid` (allowlist algoritma) |
| secret berbeda | `ErrTokenInvalid` |
| issuer / audience salah | `ErrTokenInvalid` |
| tanpa `exp` | `ErrTokenInvalid` |
| `exp` lewat (atur `now`) | `ErrTokenExpired` |
| `nbf` di masa depan | `ErrTokenInvalid` |
| `sub` = `"abc"`, `"0"`, kosong; `jti` kosong | `ErrTokenInvalid` |
| string acak, string kosong, payload diubah satu karakter | `ErrTokenInvalid` |

Helper untuk membuat token "jahat" di test: `jwt.NewWithClaims(method, claims).SignedString(key)`.

---

## Komponen 4: Model dan UserRepository

**File:** `internal/model/postgres/user.go`, `internal/repository/postgres/user.go`.

### Model (mengikuti `migrations/00001_identity_access.sql`)

```go
type User struct {
	ID              int64 `gorm:"primaryKey"`
	Name            string
	Email           string
	PasswordHash    string
	IsActive        bool  `gorm:"default:true"`
	SecurityVersion int64 `gorm:"default:1"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
```

**Perangkap GORM:** tanpa tag `default`, `Create` akan mengirim `is_active=false` dan `security_version=0` (nilai nol Go). Akibatnya user baru langsung nonaktif dan melanggar `CHECK (security_version > 0)`. Pilihan lain: set nilainya secara eksplisit di repository.

### Kontrak (di paket usecase auth)

```go
CreateWithDefaultRole(ctx context.Context, name, email, passwordHash string) (entity.User, error)
FindAuthByEmail(ctx context.Context, email string) (entity.AuthUser, error)
GetSecurityState(ctx context.Context, userID int64) (entity.SecurityState, error)
FindByID(ctx context.Context, userID int64) (entity.User, error) // for /me
```

### Panduan

- `CreateWithDefaultRole` harus atomik. Gunakan `conn(ctx, r.db).Transaction(func(tx *gorm.DB) error { ... })`; GORM otomatis memakai savepoint jika sudah ada transaksi luar.
  ```sql
  INSERT INTO user_roles (user_id, role_id) SELECT ?, id FROM roles WHERE is_default
  ```
  Jika `RowsAffected != 1` → kembalikan error (konfigurasi role default rusak), supaya transaksi di-rollback dan user tanpa role tidak pernah tersimpan.
- Email duplikat: `mapError` sudah memetakan `23505` → `entity.ErrDuplicate`.
- Roles dan permissions diambil **dalam satu statement** bersama data user (disetujui: satu snapshot, lihat tabel urutan di bawah). Kode role/permission tidak bisa berisi koma (CHECK di migration), jadi `string_agg` aman:
  ```sql
  SELECT u.id, u.name, u.email, u.is_active, u.security_version, u.created_at, u.updated_at,
    COALESCE((SELECT string_agg(r.code, ',' ORDER BY r.code)
              FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id), '') AS roles,
    COALESCE((SELECT string_agg(DISTINCT p.code, ',' ORDER BY p.code)
              FROM user_roles ur JOIN role_permissions rp ON rp.role_id = ur.role_id
              JOIN permissions p ON p.id = rp.permission_id WHERE ur.user_id = u.id), '') AS permissions
  FROM users u WHERE u.id = ?
  ```
  `FindAuthByEmail` menambah `u.password_hash` dan memakai `WHERE u.email = ?`. Fragmen SQL hanya dari konstanta internal; nilai dari user selalu lewat `?`.
- Kenapa satu statement: dengan query terpisah di READ COMMITTED, urutan "permission dulu, lalu versi" bisa menghasilkan sesi berisi izin **lama** dengan versi **baru**, dan itu lolos dari cek ulang setelah login.
- **Perangkap `Raw().Scan()`:** 0 baris tidak menghasilkan error. Cek `res.Error` dulu (error DB tetap error DB), lalu `res.RowsAffected == 0` → `entity.ErrNotFound`.
- String kosong dari `COALESCE` → `[]string{}` (bukan `nil`, karena `strings.Split("", ",")` menghasilkan `[""]`).
- `CreateWithDefaultRole` membaca user hasil insert **dengan `tx` yang sama**, bukan setelah commit. Kalau dibaca setelah commit dan pembacaan gagal, API melaporkan registrasi gagal padahal user sudah tersimpan. Di dalam transaksi, kegagalan baca ikut di-rollback.
- `GetSecurityState` hanya `SELECT is_active, security_version ... WHERE id = ?`. Ini query per request, jadi jangan memuat role di sini.
- Mapping `model.User` → `entity.User` / `entity.AuthUser` di file repository, sama seperti `toCategoryEntity`.

### Integration test (`user_integration_test.go`, `//go:build integration`)

- Create → role yang tersimpan hanya `viewer`, permission = `[category.read, product.read]`.
- Email duplikat → `entity.ErrDuplicate`, dan tidak ada baris `user_roles` yatim.
- Rollback: jalankan `UPDATE roles SET is_default=false` di test, lalu Create → error dan **tidak ada** baris di `users`. Kembalikan nilainya di `t.Cleanup`.
- User dengan dua role (beri `sales` + `warehouse` lewat SQL) → permission tanpa duplikat (`category.read` sekali).
- `FindAuthByEmail` email tidak ada → `entity.ErrNotFound`.

---

## Komponen 5: SessionStore (Redis)

**File:** `internal/repository/redisstore/session.go`. Ini *client* infrastruktur yang memang punya tanggung jawab jelas: format penyimpanan + operasi atomik.

### Format penyimpanan

```go
type sessionRecord struct { // storage format, like a GORM model; entity.Session never gets json tags
	JTI             string    `json:"jti"`
	Token           string    `json:"token"`
	SecurityVersion int64     `json:"security_version"`
	Roles           []string  `json:"roles"`
	Permissions     []string  `json:"permissions"`
	IssuedAt        time.Time `json:"issued_at"`
	ExpiresAt       time.Time `json:"expires_at"`
}
func key(userID int64) string { return "auth:session:" + strconv.FormatInt(userID, 10) }
```

### Script Lua (atomik di sisi Redis)

```go
// KEYS[1]=key ARGV[1]=json ARGV[2]=security_version ARGV[3]=ttl ms
var saveIfNotOlder = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if cur then
  local ok, data = pcall(cjson.decode, cur)
  if ok and tonumber(data.security_version) > tonumber(ARGV[2]) then return 0 end
end
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[3])
return 1`)

// KEYS[1]=key ARGV[1]=jti
var deleteIfJTI = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if not cur then return 0 end
local ok, data = pcall(cjson.decode, cur)
if ok and data.jti == ARGV[1] then return redis.call('DEL', KEYS[1]) end
return 0`)
```

Pemakaian: `n, err := saveIfNotOlder.Run(ctx, s.rdb, []string{key(id)}, payload, version, ttl.Milliseconds()).Int()`.

- `ttl <= 0` (token sudah kedaluwarsa) → error, jangan disimpan.
- `Get`: `redis.Nil` → `entity.ErrNotFound`; error lain diteruskan apa adanya, usecase yang menjadikannya 503.

### Integration test (pakai `testutil.Redis(t)`, Redis DB 15)

- Save → Get sama; `PTTL` mendekati ttl.
- R5: simpan v2, lalu SaveIfNotOlder v1 → `saved=false`, isi tetap v2; v2 lagi → `saved=true` (menimpa).
- R2/R8: `DeleteIfJTI` dengan jti lain → `false` dan key tetap ada; dengan jti yang benar → `true`.
- R3: 20 goroutine menyimpan sesi berbeda (versi sama) → Get mengembalikan salah satunya secara utuh (JSON tidak rusak).

---

## Komponen 6: Auth usecase

**File:** `app/features/auth/usecase/index.go` (interface + struct + `New`), `auth.go` (Register, Login, Logout, Me), `verify.go` (Verify).

### Kode error (definisikan seperti `ErrCategoryNotFound`)

| Var | Kind | Code |
|---|---|---|
| `ErrEmailTaken` | Conflict | `EMAIL_TAKEN` |
| `ErrInvalidPassword` | Validation | `INVALID_PASSWORD` (dengan detail field `password`) |
| `ErrInvalidCredentials` | Unauthorized | `INVALID_CREDENTIALS` ("invalid email or password") |
| `ErrAccountDisabled` | Forbidden | `ACCOUNT_DISABLED` |
| `ErrLoginRetry` | Conflict | `LOGIN_RETRY` |
| `ErrTokenExpired` | Unauthorized | `TOKEN_EXPIRED` |
| `ErrUnauthorized` | Unauthorized | `UNAUTHORIZED` |
| `ErrSessionRevoked` | Unauthorized | `SESSION_REVOKED` |

### Alur Login (tulis sendiri; ini inti yang akan ditanyakan mentor)

```
email := normalize(in.Email)
u, err := users.FindAuthByEmail
  ErrNotFound  -> hasher.CompareDummy(pw); return ErrInvalidCredentials
  err lain     -> return apperror.Unavailable(err)
!hasher.Compare(u.PasswordHash.Reveal(), pw) -> ErrInvalidCredentials
!u.IsActive  -> ErrAccountDisabled
token, claims := tokens.Issue(u.ID)
saved, err := sessions.SaveIfNotOlder(Session{..., SecurityVersion: u.SecurityVersion}, claims.ExpiresAt.Sub(now))
  err -> Unavailable;  !saved -> ErrLoginRetry
state, err := users.GetSecurityState(u.ID)
  err -> sessions.DeleteIfJTI(...) (best effort) ; Unavailable
  state.Version != u.SecurityVersion || !state.IsActive -> DeleteIfJTI ; ErrLoginRetry
log.InfoContext(ctx, "login succeeded", "op", "auth.login", "user_id", u.ID)   // never the token
```

### Alur Verify: 6 langkah di `docs/SECURITY.md`

Pemetaan error: `security.ErrTokenExpired` → `ErrTokenExpired`; `ErrTokenInvalid` → `ErrUnauthorized`; Redis/DB error → `apperror.Unavailable(err)`; sesi tidak ada, jti/token beda, nonaktif, atau versi beda → `ErrSessionRevoked`. Bandingkan dengan `subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1`.

### Unit test dengan fake (pola `category/usecase/category_test.go`)

Buat `fakeUsers`, `fakeSessions` (map in-memory + hook error), `fakeTokens`, dan hasher asli dengan `bcrypt.MinCost`.

| Test | Harapan |
|---|---|
| Register normalisasi `"  A@B.COM "` | repo menerima `a@b.com` |
| Register password 7 byte / 73 byte / 36×"é" | 400 / 400 / sukses |
| Register duplikat (`ErrDuplicate`) | 409 `EMAIL_TAKEN` |
| Login email tidak ada vs password salah | **error identik**; `CompareDummy` dipanggil untuk email yang tidak ada |
| Login user nonaktif dengan password benar | 403 |
| R4: `GetSecurityState` mengembalikan versi+1 setelah save | 409 `LOGIN_RETRY` + sesi dihapus |
| R5: `SaveIfNotOlder` → false | 409 `LOGIN_RETRY` |
| Redis error saat save / DB error saat state | 503 |
| Verify: tiap cabang di 6 langkah | kode sesuai tabel di atas |
| Verify: Redis error, DB error | 503, **tidak pernah** principal |
| Logout memanggil `DeleteIfJTI` dengan jti principal | ✓ |

---

## Komponen 7: DTO, handler, route, wiring

- `dto`: `RegisterRequest{Name, Email, Password}` (tag: `required,notblank,max=100` / `required,email,max=254` / `required`), `LoginRequest{Email, Password}`, `LoginResponse{AccessToken, TokenType, ExpiresIn, User}`, `UserResponse{ID, Name, Email, IsActive, Roles, Permissions, CreatedAt}`. Tidak ada field `role`; field tak dikenal otomatis 400.
- `handler`: sama seperti category. Logout dan Me mengambil principal dari `middleware.CurrentPrincipal(c)`.
- `app/route/auth.go`: `registerAuth(r, dep, authUC)`. Register dan login tanpa middleware; logout dan me dengan `Authenticate`.
- `app/route/route.go`: buat auth usecase sekali. Lalu `verifier := dep.Verifier; if verifier == nil { verifier = authUC }`, dan teruskan ke `registerMaster`. Integration test category tetap bisa memasang fake verifier.
- `main.go`: hapus `NotConfiguredVerifier`; `config.JWT.SecretBytes()` sudah divalidasi saat startup.
- Integration test HTTP (`app/route/auth_api_integration_test.go`): Postgres + Redis asli, mencakup semua acceptance criteria di `T1-auth.md`.

---

## Komponen 8: Verifikasi ke infrastruktur asli

Disiapkan Claude setelah komponen 7 berjalan:
- `scripts/verify-auth.sh`: alur curl lengkap (register, login, akses, replace, logout, TTL) terhadap server lokal.
- `scripts/redis-outage-check.sh`: menghentikan `fp-inventory-redis`, mengecek 503 di route terlindungi dan `/readyz`, lalu **selalu** menyalakannya lagi (`trap`) dan mengecek pemulihan.
- Grep log server untuk token/password setelah script berjalan.
- Hasil dicatat di `docs/TESTING.md`.
