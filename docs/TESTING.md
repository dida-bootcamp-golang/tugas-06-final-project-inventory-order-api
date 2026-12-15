# Testing

| Jenis | Lokasi | Infra |
|---|---|---|
| Unit | `*_test.go` tanpa build tag | – |
| Integration | `*_integration_test.go` dengan `//go:build integration` | Postgres asli, database `*_test` |

```bash
make test               # unit
make test-integration   # unit + integration (butuh make infra-up)
make check              # gofmt + vet + semua test
```

Helper `internal/testutil.DB` membuat ulang schema database test sekali per paket, mengosongkan tabel di setiap test, dan menolak DSN yang namanya tidak berakhiran `_test`.

## Hasil

Hanya hasil yang benar-benar dijalankan yang dicatat di sini.

### 2026-12-16: fondasi + Category

Lingkungan: macOS arm64, Go 1.27.4, Docker 29.8.2 (OrbStack), postgres:17-alpine, redis:7-alpine.

| Perintah | Hasil |
|---|---|
| `go build ./...`, `go vet ./...`, `go vet -tags integration ./...` | OK |
| `gofmt -l .` | kosong |
| `go test -tags integration -race -count=1 -p 1 ./...` | **48 PASS, 0 FAIL**, tidak ada data race (hitungan termasuk subtest) |
| `go run . migrate up` → `migrate reset` → `migrate up` | versi 4, OK |
| `go run . seed` (2x) | idempotent: 4 users, 4 user_roles, 34 role_permissions, 10 products, 9 stock_movements, 3 customers; rekonsiliasi ledger 0 selisih |
| curl `/healthz`, `/readyz` | 200; readyz `postgres: ok, redis: ok` |
| curl route terproteksi tanpa token / `Bearer` kosong / `B` | 401 (tidak panic) |
| curl `PATCH /healthz` | 405 `METHOD_NOT_ALLOWED` (dicek ulang setelah perbaikan, lihat di bawah) |
| SIGINT ke server | log: shutdown signal → http server stopped → redis closed → postgres closed |

Cakupan test utama:
- Config: default, JSON, override env (termasuk tipe durasi/bool/int), nilai wajib hilang, nilai invalid, file eksplisit hilang, JSON rusak, contoh config menolak placeholder secret.
- Query: default untuk absen/kosong, nilai invalid ditolak (bukan di-fallback), semua error dilaporkan sekaligus, `sort_by` injeksi, filter opsional.
- Validator: body kosong, JSON rusak, tipe salah, field tak dikenal (mass assignment), blank, panjang, path nested `items[1].id`, batas body.
- Middleware: 9 variasi header Bearer rusak → 401 tanpa memanggil verifier; error verifier → 401/503/500; permission all-of; verifier belum dikonfigurasi → 503.
- Category usecase: normalisasi, id dari path, terjemahan error, cause internal tidak bocor ke client.
- Category repository (Postgres): CRUD, unique case-insensitive, FK menolak delete, search + sort + pagination + halaman kosong, wildcard LIKE literal, payload SQL injection inert.
- TxManager: rollback termasuk transaksi bersarang, commit.
- HTTP Category (router asli + Postgres): alur lengkap, 17 kasus input buruk dengan status, kode, `meta.error`, `data:null`, dan `log_code == X-Request-ID`.

### 2026-12-16: T1 Authentication (commit `bc69eca`)

| Perintah | Exit | Hasil |
|---|---|---|
| `go test -race -count=1 -v ./app/features/auth/usecase/` | 0 | 20 test + 11 subtest PASS (R1–R8, login gagal identik, >72 byte, fail closed, log bersih) |
| `make check` (vet + gofmt + `test-integration`) | 0 | 12 paket `ok`; output tidak lagi memuat kredensial (0 kemunculan) |
| `go test -tags integration -race -count=1 -p 1 -v ./...` | 0 | **115 PASS, 0 FAIL**, 0 data race (termasuk subtest) |
| `scripts/verify-auth.sh` (binary asli, DB `_test`, Redis DB 15, port 8091) | 0 | **23 passed, 0 failed** |
| `scripts/outage-check.sh` (stop/start `fp-inventory-redis` lalu `fp-inventory-postgres`) | 0 | **15 passed, 0 failed**; kedua kontainer kembali `healthy` |

`verify-auth.sh` membuktikan: health/readyz, register (email dinormalisasi, hanya role `viewer`, tanpa field password), duplikat 409, mass assignment 400, login salah dan email tak dikenal sama-sama 401 `INVALID_CREDENTIALS`, login 200, PTTL sesi Redis 899036 ms (≈15 menit), `/me` dengan/tanpa token, viewer boleh baca category tapi 403 saat membuat, login kedua mencabut token pertama (`SESSION_REVOKED`), kenaikan `security_version` setelah perubahan role mencabut sesi, login ulang membawa role baru, logout menghapus kunci sesi, log server tidak memuat password/token/kredensial DB/Redis.

`outage-check.sh` membuktikan: Redis mati → `/readyz`, `/me`, route category, dan login semuanya 503; Redis pulih → token yang sama berlaku lagi (AOF menyimpan sesi). Postgres mati → `/readyz`, `/me`, login 503; pulih → token yang sama berlaku lagi.

Data development tidak tersentuh: setelah semua script, `inventory_order` tetap 4 users / 10 products / 9 stock_movements, Redis DB 0 kosong.

**Perbaikan yang ditemukan saat verifikasi:** go-redis mengabaikan deadline context pada baca/tulis socket kecuali `ContextTimeoutEnabled: true`. Tanpa itu, `DeleteIfJTI` dengan deadline 200 ms terhadap server yang diam baru kembali setelah ±5,6 s. Sekarang `config.RedisOptions` mengaktifkannya; `TestDeleteRespectsContextDeadline` gagal tanpa perbaikan dan lulus dengan perbaikan.
