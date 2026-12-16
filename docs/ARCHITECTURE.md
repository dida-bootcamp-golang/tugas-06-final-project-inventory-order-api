# Arsitektur

Modular monolith: satu binary dan satu database, dengan batas modul yang jelas. Modul bisa dipisah jadi service tersendiri nanti tanpa membongkar usecase.

| Modul | Path API | Kandidat service di masa depan |
|---|---|---|
| auth, users (profil, user & role management) | `/api/auth/v1`, `/api/users/v1` | micro-users |
| master (category, product, customer) | `/api/master/v1` | micro-master |
| inventory (stok masuk/keluar/penyesuaian, ledger) | `/api/inventory/v1` | micro-inventory |
| sales (order) | `/api/sales/v1` | micro-sales |

Microservices, gRPC, dan message broker sengaja tidak dibuat. Membuat order harus mengurangi stok dalam **satu** transaksi database. Kalau dipisah per service, dibutuhkan saga/outbox, idempotensi, dan retry, sehingga kompleksitasnya naik tanpa manfaat untuk skala project ini.

## Layer dan tanggung jawab

| Komponen | Lokasi | Tanggung jawab | Tidak boleh |
|---|---|---|---|
| Router | `app/route/*.go` | grouping path + versi, memasang middleware, wiring DI (repo → usecase → handler) | berisi logika bisnis |
| Middleware | `app/middleware/` | request id, access log, recovery, body limit, autentikasi, permission | query bisnis |
| Handler | `app/features/<f>/handler/` | bind + validasi format, parse query, panggil usecase, ubah entity → response DTO | mengakses DB/Redis |
| Request/Response DTO | `app/features/<f>/dto/` | bentuk JSON per operasi, tag validasi, mapping ke input usecase / dari entity | dipakai di repository |
| Validator | `common/validator/` | binding JSON, tag kustom, terjemahan error per field | aturan bisnis |
| Usecase | `app/features/<f>/usecase/` | aturan bisnis, transaksi (lewat `TxManager`), terjemahan error repository → `apperror` | import Gin, GORM, Redis |
| Repository interface | di paket usecase (konsumen) | kontrak minimal yang dibutuhkan usecase itu | – |
| Repository implementation | `internal/repository/postgres/` | query GORM, mapping model ↔ entity, terjemahan error driver | mengembalikan model GORM |
| Persistence model | `internal/model/postgres/` | struct GORM yang mencerminkan migration | dipakai di usecase/handler |
| Entity | `internal/entity/` | tipe domain + error persistensi (`ErrNotFound`, ...) | import framework |
| Common | `common/` | config, error contract, envelope response, query parser, logger | bergantung ke fitur |

### Komponen yang sengaja tidak dibuat

| Komponen | Keputusan | Alasan |
|---|---|---|
| DAO | tidak ada | repository langsung memakai GORM. DAO terpisah hanya akan meneruskan panggilan |
| Mapper package | tidak ada | `toXxxEntity` ada di file repository, `NewXxxResponse` di DTO. Mapping dekat dengan pemakainya |
| Service (teknis) | dibuat saat dibutuhkan | `PasswordHasher` dan `TokenIssuer` di fitur auth, didefinisikan sebagai interface di usecase |
| Client | `redis` session store saja | tidak ada sistem eksternal lain |

## Aturan dependency

```
handler -> usecase -> (interface milik usecase) <- repository/postgres -> model/postgres
   |          |                                         |
   +-> dto    +-> entity, apperror                      +-> entity
```

- `usecase` tidak meng-import `gin`, `gorm`, atau `redis`. Pengecekannya:
  `grep -rE '"(github.com/gin-gonic/gin|gorm.io/gorm|github.com/redis)' app/features/*/usecase internal/entity` harus kosong.
- Transaksi: usecase memanggil `TxManager.WithinTx(ctx, fn)`. Repository yang dipanggil dengan `ctx` dari `fn` otomatis ikut transaksi yang sama (`internal/repository/postgres/postgres.go` → `conn`).
- `context.Context` diteruskan dari `c.Request.Context()` sampai GORM (`WithContext`), sehingga request id ikut masuk ke log SQL.

## Alur request: fitur referensi Category

`POST /api/master/v1/categories`

| Langkah | File → fungsi | Yang terjadi |
|---|---|---|
| 1 Router | `app/route/master.go` → `registerMaster` | route terdaftar dengan `Feature("category")`, `Authenticate`, `RequirePermission("category.write")` |
| 2 Middleware global | `app/middleware/observability.go` → `RequestID`, `AccessLog`, `Recovery`, `BodyLimit` | request id dibuat dan disimpan di context |
| 3 Middleware auth | `app/middleware/auth.go` → `Authenticate`, `RequirePermission` | parsing header Bearer secara ketat, `SessionVerifier.Verify`, cek permission → 401/403 |
| 4 Handler | `app/features/category/handler/category.go` → `Create` | `validator.BindJSON` ke `dto.CategoryRequest` (field tak dikenal ditolak) |
| 5 DTO → input | `app/features/category/dto/category.go` → `ToInput` | request DTO → `usecase.CategoryInput` |
| 6 Usecase | `app/features/category/usecase/category.go` → `Create` | normalisasi nama, panggil `Repository.Create`, terjemahkan error, log `op=category.create` |
| 7 Repository | `internal/repository/postgres/category.go` → `Create` | entity → `model.Category`, `INSERT ... RETURNING`, `mapError` |
| 8 PostgreSQL | `migrations/00003_master_data.sql` | unique index `lower(name)` menolak duplikat → `entity.ErrDuplicate` → 409 `CATEGORY_NAME_TAKEN` |
| 9 Mapping | `toCategoryEntity` | model → `entity.Category` |
| 10 Response | `dto.NewCategoryResponse` + `api.Created` | entity → `CategoryResponse` → envelope `meta`/`data` |

Untuk menelusuri request di log: ambil `meta.log_code` dari response, lalu jalankan `grep <log_code>` pada log aplikasi. Hasilnya menampilkan baris usecase (`op`), SQL (jika `log_sql=true`), dan access log.

## Alur transaksi: membuat Sales Order

`POST /api/sales/v1/orders` (permission `order.create`). Semua langkah 3–9 ada di **satu** transaksi (`TxManager.WithinTx`); error di langkah mana pun membatalkan semuanya.

| Langkah | File → fungsi | Yang terjadi |
|---|---|---|
| 1 Handler | `app/features/order/handler/handler.go` → `Create` | bind `CreateOrderRequest` (1–50 item, `product_id` unik, qty 1–1000), actor dari principal |
| 2 Usecase | `app/features/order/usecase/order.go` → `Create` | buka transaksi |
| 3 Customer | `OrderRepository.CustomerIsActive` | `SELECT … FOR SHARE`: customer tidak bisa dinonaktifkan/dihapus selama transaksi |
| 4 Kunci produk | `OrderRepository.LockProducts` | `SELECT … FOR UPDATE ORDER BY id`: urutan kunci selalu sama → tidak ada deadlock antar order |
| 5 Validasi | usecase | produk ada & aktif, stok cukup (422/409 dengan `items[i].product_id`); harga diambil dari DB, bukan dari client |
| 6 Total | `entity.PriceLines` | subtotal dan total dengan cek overflow int64 |
| 7 Simpan | `InsertOrder`, `InsertItems`, `InsertHistory` | header, item, histori status `confirmed` |
| 8 Stok + ledger | `moveStock` → `InventoryRepository.ChangeStock` + `InsertMovement` | `UPDATE products SET stock = stock + ? WHERE id = ? AND stock + ? >= 0 RETURNING …`, lalu baris `stock_movements` tipe `sale` |
| 9 Baca ulang | `OrderRepository.GetDetail` | Preload customer, items.product, histori, user (hanya id + name) di dalam transaksi |
| 10 Response | `dto.NewOrderDetail` + `api.Created` | 201 dengan detail nested |

`Complete`/`Cancel` memakai `UPDATE orders SET status = … WHERE id = ? AND status = 'confirmed'`: jika 0 baris berubah → 409 `INVALID_ORDER_STATE`. Karena itu dua request cancel bersamaan hanya bisa menang satu, dan stok hanya dikembalikan sekali.

## Startup dan shutdown

`main.go` → `run`:
1. `config.Load`: default, lalu JSON, lalu env `APP_*`, kemudian validasi. Kalau gagal, aplikasi exit 1.
2. `logger.New`: slog JSON dengan `service` dan `env`.
3. Subcommand `serve` | `migrate <cmd>` | `seed`. Migration tidak pernah berjalan otomatis saat `serve`.
4. `serve`: `OpenPostgres` (pool + ping) → `OpenRedis` (ping) → `route.New` → `http.Server` dengan timeout.
   Listener dibuka di `serve`, lalu `serveOn` menjalankan server di listener itu (test shutdown memakai listener sendiri).
5. SIGINT/SIGTERM → `srv.Shutdown(shutdown_timeout)`: listener ditutup, request yang sedang berjalan ditunggu sampai selesai → tutup Redis → tutup pool Postgres. Dibuktikan oleh `TestGracefulShutdownDrainsInFlightRequest`.
