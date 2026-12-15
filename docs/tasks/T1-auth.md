# T1: Auth dan sesi Redis

Panduan langkah demi langkah ada di [T1-walkthrough.md](T1-walkthrough.md).

Requirement: 7, 8, 9, 22. Desain keamanan lengkap ada di `docs/SECURITY.md`. Baca itu dulu.

## Endpoint

| Method | Path | Middleware | Sukses |
|---|---|---|---|
| POST | `/api/auth/v1/register` | – | 201, user baru dengan role default `viewer` |
| POST | `/api/auth/v1/login` | – (rate limit opsional) | 200 `{access_token, token_type: "Bearer", expires_in, user: {id, name, email, roles, permissions}}` |
| POST | `/api/auth/v1/logout` | `Authenticate` | 200 |
| GET | `/api/auth/v1/me` | `Authenticate` | 200 profil + roles + permissions |

## File yang dibuat

```
internal/entity/user.go                   User (tanpa password hash di response), AuthUser (untuk login: + PasswordHash, SecurityVersion, Roles, Permissions)
internal/model/postgres/user.go           model users (+ relasi roles jika perlu)
internal/repository/postgres/user.go      UserRepository
internal/repository/redisstore/session.go      SessionStore (go-redis)
internal/security/password.go             bcrypt hasher
internal/security/jwt.go                  issue + parse JWT (golang-jwt/jwt/v5)
app/features/auth/{handler,usecase,dto}/  mengikuti pola category
app/route/auth.go                         registerAuth; pasang verifier asli di route.go/main.go
```

## Kontrak yang disarankan (di `app/features/auth/usecase/index.go`)

```go
type UserRepository interface {
    // CreateWithDefaultRole inserts the user and assigns roles.is_default in one transaction.
    CreateWithDefaultRole(ctx context.Context, u entity.User, passwordHash string) (entity.User, error)
    FindAuthByEmail(ctx context.Context, email string) (entity.AuthUser, error) // includes roles + DISTINCT permissions
    GetSecurityState(ctx context.Context, userID int64) (active bool, version int64, err error)
}

type SessionStore interface {
    // SaveIfNotOlder stores s with ttl unless the stored session has a higher SecurityVersion (R5).
    SaveIfNotOlder(ctx context.Context, s entity.Session, ttl time.Duration) (saved bool, err error)
    Get(ctx context.Context, userID int64) (entity.Session, error)            // entity.ErrNotFound when missing
    DeleteIfJTI(ctx context.Context, userID int64, jti string) (bool, error) // Lua compare-and-delete
}

type PasswordHasher interface {
    Hash(password string) (string, error)
    Compare(hash, password string) bool
}

type TokenManager interface {
    Issue(userID int64) (token string, claims entity.TokenClaims, err error) // jti, exp
    Parse(token string) (entity.TokenClaims, error)                          // ErrTokenExpired vs invalid
}

type Usecase interface {
    Register(ctx context.Context, in RegisterInput) (entity.User, error)
    Login(ctx context.Context, in LoginInput) (LoginResult, error)
    Logout(ctx context.Context, p entity.Principal) error
    Me(ctx context.Context, p entity.Principal) (entity.User, error)
    Verify(ctx context.Context, token string) (entity.Principal, error) // satisfies middleware.SessionVerifier
}
```

## Aturan bisnis

1. Register:
   - Email di-trim dan di-lowercase.
   - Password 8–72 byte.
   - Nama 1–100.
   - Body tidak boleh berisi `role` (sudah otomatis ditolak sebagai field tak dikenal).
   - Email sudah terdaftar → 409 `EMAIL_TAKEN`; andalkan unique constraint, jangan hanya pre-check.
2. Login:
   - Email tidak ada atau password salah → 401 `INVALID_CREDENTIALS` dengan pesan yang sama. Untuk email yang tidak ada, jalankan bcrypt dummy.
   - User nonaktif → 403 `ACCOUNT_DISABLED`.
   - Sukses → JWT + `SessionStore.Save` dengan TTL = `exp - now`.
   - Simpan sesi dengan `SaveIfNotOlder`. Jika `saved=false` → 409 `LOGIN_RETRY` (R5).
   - Lalu baca ulang `security_version`. Kalau berubah → `DeleteIfJTI` + 409 `LOGIN_RETRY` (R4).
3. Verify: ikuti 6 langkah di `docs/SECURITY.md`. Redis/DB error → `apperror.Unavailable` (503), **tidak pernah** dianggap lolos.
4. Logout: `DeleteIfJTI(userID, principal.SessionID)`.
5. Jangan pernah me-log token, password, hash, maupun isi sesi.

## Acceptance criteria (tulis sebagai test)

- [ ] Register → 201; registrasi ulang dengan email yang sama (huruf besar) → 409; body dengan `role` → 400.
- [ ] User baru hanya punya role `viewer`.
- [ ] Login salah email dan salah password → respons identik (status, code, message).
- [ ] Login → token bisa dipakai ke `GET /api/master/v1/categories` (viewer punya `category.read`) dan `POST` → 403.
- [ ] Login kedua → token pertama 401 `SESSION_REVOKED`.
- [ ] Logout → token yang sama 401; token lama tidak bisa logout sesi baru.
- [ ] Token dengan `alg: none`, signature salah, issuer/audience salah, atau kedaluwarsa → 401.
- [ ] TTL key Redis ≈ `expires_in` (toleransi beberapa detik).
- [ ] Redis mati (`docker stop fp-inventory-redis`) → route terlindungi 503, bukan 200. Nyalakan lagi sesudahnya.
- [ ] `UPDATE users SET security_version = security_version + 1` langsung di DB → token yang sedang aktif 401.
- [ ] Race R1–R8 di `docs/SECURITY.md` punya test (R4/R5 di level usecase dengan fake repository, R2/R3/R5 di level Redis).
- [ ] PostgreSQL tidak tersedia saat verify (fake `GetSecurityState` mengembalikan error) → 503.
- [ ] Log aplikasi tidak mengandung token atau password (cek dengan grep setelah menjalankan test).

## Tips

- Integration test untuk Redis butuh DB Redis terpisah (mis. `db=15`) supaya tidak menyentuh sesi dev.
- `jwt.ParseWithClaims(token, &claims, keyFunc, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(...), jwt.WithAudience(...), jwt.WithExpirationRequired())`
- Lua compare-and-delete:
  `local v = redis.call('GET', KEYS[1]) if v and cjson.decode(v).jti == ARGV[1] then return redis.call('DEL', KEYS[1]) end return 0`
