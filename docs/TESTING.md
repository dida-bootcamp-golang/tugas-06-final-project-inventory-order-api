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

### 2026-12-16: T2–T6, koleksi API, verifikasi penuh (dikerjakan otonom oleh Claude)

| Perintah | Exit | Hasil |
|---|---|---|
| `make check` | 0 | 16 paket `ok`; 0 kemunculan kredensial di output |
| `go test -tags integration -race -count=1 -p 1 -v ./...` | 0 | **151 PASS, 0 FAIL**, 0 data race (termasuk subtest) |
| `scripts/verify-auth.sh` | 0 | 23 passed, 0 failed |
| `scripts/outage-check.sh` (diulang pada kode akhir) | 0 | 15 passed, 0 failed; kedua kontainer kembali `healthy` |
| `scripts/run-collections.sh` | 0 | Postman (newman): 54 request, 54 assertion, 0 gagal. Bruno CLI: 54 request, 54 test, 0 gagal |
| Migration di DB sementara `inventory_order_verify` | 0 | up → 12 tabel; 4× down → 0 tabel; up lagi → 12 tabel; DB dihapus setelahnya |
| `seed` 2× di DB sementara | 0 | jumlah baris identik (4 user / 4 role / 17 permission / 34 role_permission / 3 kategori / 10 produk / 3 customer / 9 movement); 0 hash non-bcrypt |
| `serve` lalu SIGTERM | 0 | `/healthz` 200, `/readyz` 200, route tanpa token 401; log "shutdown signal received" → "http server stopped"; 0 baris log berisi password/token |

Yang **belum** dibuktikan: request yang sedang berjalan saat shutdown benar-benar diselesaikan (percobaan kami mengirim request setelah listener ditutup, jadi hasilnya tidak berarti). CI GitHub Actions belum pernah dijalankan (tidak ada remote).

Test penting per fitur:
- Product/Customer: CRUD, SKU unik (validator memaksa huruf besar) dan email customer unik (di-lowercase di usecase; di DB unique index parsial pada `email`, bukan `lower(email)`), kategori tidak ada → 422, delete yang masih dipakai → 409, filter + sort + pagination, `is_active=false` saat create tersimpan.
- Inventory: `TestConcurrentStockOutNeverOversells` (20 stock-out paralel), `TestConcurrentAdjustmentsStayConsistent` (ledger kontinu: `stock_before` = `stock_after` sebelumnya), `TestStockOverflowIsRejected`, `TestStockOutBeyondStockChangesNothing`.
- Order: `TestCreateOrderFailureAfterPartialWritesRollsBack` (test double gagal pada `InsertMovement` kedua → order, item, histori, stok, ledger semuanya kembali), `TestConcurrentOrdersForLastUnit`, `TestConcurrentOrdersOppositeItemOrderNoDeadlock`, `TestCancelRestoresStockOnce`, `TestConcurrentTransitionsOnlyOneWins`, `TestCompleteThenCancelIsRejected`. Tidak ada endpoint "gagal buatan" di API; kegagalan disimulasikan hanya di test.
- User/RBAC: ganti password → token lama 401 dan password lama 401; cabut permission role sales → **semua** user sales 401, login ulang tanpa permission itu; ganti role → token 401; nonaktif → login 403; admin terakhir (sekuensial lewat HTTP dan 25 putaran paralel di usecase); Redis `DEL` gagal → token lama tetap ditolak (3 kasus).

Uji mutasi (di git worktree sementara, kode utama tidak disentuh):

| Mutasi | Tertangkap oleh |
|---|---|
| cancel tanpa syarat `status = 'confirmed'` | test order (exit 1) |
| update stok tanpa syarat `stock + delta >= 0` | test inventory/order (exit 1) |
| tanpa cek jumlah admin (`n == 0`) | `TestLastAdminIsProtected` |
| tanpa kunci role admin | awalnya **lolos** (race HTTP terlalu sempit); setelah ditambah `TestLastAdminUnderConcurrency` → tertangkap |
| ubah permission role tanpa menaikkan `security_version` | awalnya **lolos** (DEL Redis menutupi); setelah ditambah kasus "role permissions replaced" dengan Redis gagal → tertangkap |
| ekspektasi status Bruno diubah ke 418 | `run-collections.sh` exit 1 (53/54), menyebut file yang gagal |

### 2026-12-16: Stabilisasi akhir (graceful shutdown + verifikasi ulang)

`serve` dipecah: `serve` membuka listener, `serveOn` menjalankan server di listener itu (perilaku produksi sama). Tidak ada endpoint baru; test membungkus handler asli dengan penahan request khusus test.

`TestGracefulShutdownDrainsInFlightRequest` (`main_shutdown_integration_test.go`, Postgres `_test` + Redis DB 15, sinkronisasi dengan channel, tanpa sleep):
1. menunggu log "http server listening";
2. request `GET /readyz` masuk ke handler lalu ditahan (`entered`);
3. context dibatalkan (setara SIGTERM) → listener tertutup (dideteksi lewat wrapper `Close`) → `net.Dial` baru ditolak → `serveOn` belum kembali;
4. request dilepas → 200 dengan `postgres: ok, redis: ok` (koneksi infrastruktur masih hidup selama drain);
5. `serveOn` kembali `nil`; urutan log: shutdown signal → access log `/readyz` → http server stopped → redis connection closed → postgres connection closed.

| Cek | Exit | Hasil |
|---|---|---|
| test di atas, `-race -count=10` lalu `-count=5` | 0 | stabil |
| mutasi: `srv.Close()` sebelum `Shutdown` | 1 | "serveOn returned while a request was still in flight" |
| mutasi: Redis ditutup sebelum shutdown | 1 | request in-flight mendapat 503 |
| `make check` | 0 | 17 paket `ok`, 0 baris FAIL |
| integration penuh `-race -p 1 -v ./...` | 0 | **152 PASS, 0 FAIL, 0 race** |
| `scripts/verify-auth.sh` / `scripts/outage-check.sh` | 0 / 0 | 23/23, 15/15 |
| `scripts/run-collections.sh` | 0 | Postman 54 request / 54 assertion, 0 gagal; Bruno 54 request / 54 test lulus |
| runner mendeteksi kegagalan (worktree, ekspektasi diubah ke 418) | 1 / 1 | Postman: `AssertionError`; Bruno: 53/54 |
| OpenAPI vs route Gin | – | 40 = 40, tidak ada selisih; generator dijalankan ulang tanpa perubahan |
| rekonsiliasi ledger DB `_test` setelah koleksi | – | 0 produk selisih, 0 putus rantai `stock_before`/`stock_after` |
| kredensial di semua output perintah | – | 0 kemunculan (password Postgres, Redis, JWT secret) |

Catatan: percobaan pertama test ini gagal di suite penuh karena startup (dua hash bcrypt cost 12 di bawah `-race`) melebihi timeout client 15 s. Test diperbaiki agar menunggu event "listening" dan memakai `APP_AUTH_BCRYPT_COST=10`; kode produksi tidak diubah untuk itu. Perbaikan kecil lain: pool Postgres pada subcommand `seed` kini ditutup.

GitHub Actions belum dijalankan pada tahap ini (remote dibuat saat publikasi, lihat bagian berikut).

### 2026-12-16: Publikasi dan GitHub Actions

Repository: https://github.com/dida-bootcamp-golang/tugas-06-final-project-inventory-order-api. Workflow `.github/workflows/ci.yml` (ubuntu-latest, service container `postgres:17-alpine` dan `redis:7-alpine` dengan kredensial khusus CI `ci`/`ci`, bukan kredensial lokal): gofmt → vet (dengan dan tanpa tag integration) → build → unit test `-race` → integration test `-race -p 1 -v` (step gagal jika ada test `SKIP`) → cek `.env`/`config.json` tidak ter-commit. `testutil.SkipOrFail` membuat test infrastruktur **gagal** (bukan skip) jika env test hilang saat `CI` diset.

| Run | Commit | Hasil |
|---|---|---|
| https://github.com/dida-bootcamp-golang/tugas-06-final-project-inventory-order-api/actions/runs/49688240626 | `fbcf1f6` | **gagal**: `TestCategoryCRUD` "created_at must not change on update" |
| https://github.com/dida-bootcamp-golang/tugas-06-final-project-inventory-order-api/actions/runs/49689488554 | `ef94e17` | **lulus**: 152 PASS, 0 FAIL, 0 SKIP |

Akar masalah run pertama: category `Create` mengembalikan timestamp buatan Go (`NowFunc`), bukan yang tersimpan. Di Linux resolusinya nanodetik, sedangkan PostgreSQL menyimpan mikrodetik, sehingga response `POST` berbeda dengan `GET` berikutnya. Di macOS jam hanya beresolusi mikrodetik, jadi tidak terlihat secara lokal. Perbaikan: `Clauses(clause.Returning{})` agar nilai diambil dari baris tersimpan, ditambah assertion bahwa hasil `Create` sama dengan `GetByID`. Repository lain sudah memakai `RETURNING` atau membaca ulang dari DB.
