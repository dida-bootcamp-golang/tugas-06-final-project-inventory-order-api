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
