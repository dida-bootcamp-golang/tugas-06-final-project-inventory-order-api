# Panduan Presentasi dan Review Mentor

Disusun oleh Claude sebagai bahan latihan. Isinya bukan pernyataan bahwa pemilik project sudah memahami semua kode: itu hanya bisa dibuktikan dengan latihan langkah-langkah di bawah tanpa membaca catatan.

Persiapan (±5 menit sebelum review):

```bash
make infra-up && make migrate-up && make seed
make run                      # terminal 1, log JSON
# terminal 2: Bruno (environment local, isi secret adminPassword = DevOnly#2026) atau curl
```

## Langkah 1: Demo (5–7 menit)

Urutan yang menceritakan satu alur bisnis utuh. Jalankan folder Bruno sesuai urutan, atau request satu per satu:

1. `GET /readyz` → Postgres dan Redis `ok`.
2. Login admin → tunjukkan `access_token`, `expires_in`, `roles`, `permissions`.
3. Buat kategori → produk (stok 0; stok **tidak** bisa diisi dari endpoint produk).
4. `stock-in` 10 → `stock-out` 1 → `adjustments` counted 20 → daftar `stock-movements`: setiap baris punya `stock_before`/`stock_after`.
5. Buat customer → buat order qty 2 → stok produk turun 2, ada movement `sale`.
6. `complete` order → coba `cancel` → 409 `INVALID_ORDER_STATE`.
7. Order kedua → `cancel` → stok kembali.
8. Login sebagai `viewer@inventory.test` → `POST` produk → 403 `FORBIDDEN`.
9. Admin mencabut role sales dari user sales → token sales langsung 401 `SESSION_REVOKED`.
10. Logout → `GET /me` → 401.

## Langkah 2: Inspeksi request

Tunjukkan satu request lengkap:

- Header: `Authorization: Bearer <jwt>`, `X-Request-ID` di response.
- Envelope: `meta.log_code` = request id, `meta.code`, `meta.error.details` untuk validasi (`items[0].quantity`).
- Coba input buruk: field tak dikenal (`"stock": 999` di produk) → 400 `VALIDATION_ERROR` (mencegah mass assignment); `sort_by=password_hash` → 400 `INVALID_QUERY_PARAMETER`.
- Ambil `log_code`, lalu `grep <log_code>` di log server: muncul access log dan log usecase dengan `op=`. Tunjukkan bahwa password dan token tidak pernah tercatat.

## Langkah 3: Telusuri source code

Siapkan untuk dibuka cepat (urutan sesuai alur request):

| Pertanyaan mentor | File |
|---|---|
| "Route dan versi API di mana?" | `app/route/route.go`, `app/route/sales.go` |
| "Middleware JWT + Redis?" | `app/middleware/auth.go` → `app/features/auth/usecase/verify.go` |
| "Transaksinya di mana?" | `app/features/order/usecase/order.go` → `Create`, `internal/repository/postgres/postgres.go` → `WithinTx`, `conn` |
| "Kenapa tidak oversell?" | `internal/repository/postgres/order.go` → `LockProducts`, `inventory.go` → `ChangeStock` |
| "Response nested?" | `internal/repository/postgres/order.go` → `GetDetail` (Preload) |
| "DTO vs model vs entity?" | `app/features/order/dto/order.go`, `internal/model/postgres/order.go`, `internal/entity/order.go` |
| "Validasi?" | `common/validator/validator.go`, tag `binding` di DTO |
| "Login dan session?" | `app/features/auth/usecase/auth.go` → `Login` (bagian yang ditulis user) |

Alur lengkap per langkah ada di `docs/ARCHITECTURE.md` ("Alur transaksi: membuat Sales Order").

## Langkah 4: SQL

Jalankan di `docker exec -it fp-inventory-postgres psql -U <user> -d inventory_order`:

```sql
-- stok produk sama dengan jumlah ledger (harus 0 baris)
SELECT p.id, p.stock, COALESCE(SUM(m.quantity_change), 0) AS ledger
FROM products p LEFT JOIN stock_movements m ON m.product_id = p.id
GROUP BY p.id HAVING p.stock <> COALESCE(SUM(m.quantity_change), 0);

-- isi satu order: header, item, histori, movement (data seed tidak punya order: jalankan setelah demo langkah 5, ganti id)
SELECT o.order_number, o.status, o.total_amount, i.product_id, i.quantity, i.unit_price, i.subtotal
FROM orders o JOIN order_items i ON i.order_id = o.id WHERE o.id = 1;
SELECT from_status, to_status, reason, changed_at FROM order_status_histories WHERE order_id = 1 ORDER BY id;
SELECT type, quantity_change, stock_before, stock_after FROM stock_movements WHERE order_id = 1;

-- RBAC efektif seorang user
SELECT u.email, r.code AS role, p.code AS permission
FROM users u JOIN user_roles ur ON ur.user_id = u.id JOIN roles r ON r.id = ur.role_id
JOIN role_permissions rp ON rp.role_id = r.id JOIN permissions p ON p.id = rp.permission_id
WHERE u.email = 'sales@inventory.test' ORDER BY p.code;

-- password tersimpan sebagai bcrypt
SELECT email, left(password_hash, 7) AS prefix, security_version FROM users;
```

Constraint yang bisa ditunjukkan: `\d order_items` → `CHECK (subtotal = quantity * unit_price)`, FK `ON DELETE RESTRICT`; `\d products` → `UNIQUE (sku)` (SKU selalu huruf besar karena validator `sku`); `\d customers` → unique index parsial `customers_email_key ... WHERE email IS NOT NULL` (banyak customer boleh tanpa email; email di-lowercase di usecase sebelum disimpan); `\d stock_movements` → `CHECK (stock_after >= 0)`.

Sesi Redis: `docker exec -it fp-inventory-redis redis-cli`, lalu ketik `AUTH <password dari .env>` di prompt (jangan pakai `-a`, karena password akan tersimpan di history shell) → `SCAN 0 MATCH auth:session:*`, `TTL auth:session:1`.

## Langkah 5: Operasional

- Migration: `make migrate-status`, `make migrate-down`, `make migrate-up` (goose, file SQL di `migrations/`, di-embed ke binary).
- Seed idempotent: `make seed` dua kali, jumlah baris tidak berubah.
- Test: `make check` (gofmt + vet + semua test, butuh Docker). Test berjalan di database `*_test` dan Redis DB 15, sehingga data dev aman.
- Ketahanan: `scripts/outage-check.sh` mematikan Redis lalu Postgres → API menjawab 503 (fail closed), lalu pulih.
- Shutdown: Ctrl+C → log "shutdown signal received" → "http server stopped" → Redis dan Postgres ditutup. Bukti otomatis: `TestGracefulShutdownDrainsInFlightRequest` di `main_shutdown_integration_test.go` menahan request `/readyz` di dalam handler, memulai shutdown, memastikan listener tertutup dan koneksi baru ditolak, lalu request itu tetap selesai 200 dengan Postgres + Redis `ok`, dan baru setelah itu Redis lalu Postgres ditutup.

## Pertanyaan yang mungkin diajukan mentor

| Pertanyaan | Inti jawaban |
|---|---|
| Kenapa JWT masih dicek ke Redis? Bukankah JWT stateless? | Supaya bisa dicabut: logout, ganti password, ganti role. Satu sesi per user di `auth:session:{id}`; login baru menggantikan sesi lama. |
| Apa yang terjadi kalau Redis mati? | Fail closed: route terproteksi 503, bukan dilewati. Dibuktikan `outage-check.sh`. |
| Kenapa ada `security_version`? | Kalau `DEL` Redis gagal setelah perubahan role, token lama tetap ditolak karena versi di sesi ≠ versi di DB. |
| Bagaimana mencegah dua order mengambil unit terakhir? | `SELECT … FOR UPDATE` pada produk, plus `UPDATE … WHERE stock + delta >= 0`. Test: 2 order paralel untuk 1 unit → tepat satu berhasil. |
| Kenapa produk dikunci `ORDER BY id`? | Dua order dengan item terbalik (A,B vs B,A) bisa deadlock; urutan kunci yang sama mencegahnya. |
| Kalau error di tengah transaksi? | Seluruh transaksi di-rollback. Test memakai test double yang gagal di movement kedua, lalu memeriksa tidak ada order/item/histori/movement tersisa dan stok kembali. |
| Kenapa harga diambil dari DB, bukan dari request? | Client tidak boleh menentukan harga. Harga dikunci bersama baris produk. |
| Kenapa stok tidak bisa diubah lewat endpoint produk? | Stok hanya berubah lewat ledger (`stock_movements`), jadi selalu bisa diaudit dan direkonsiliasi. |
| Bedanya entity, model, DTO? | DTO = bentuk JSON (handler); entity = tipe domain (usecase); model = struct GORM (repository). Mapping model → entity di repository. |
| Kenapa interface didefinisikan di usecase? | Usecase menentukan kebutuhannya; repository hanya memenuhinya. Memudahkan fake di test. |
| Bagaimana mencegah SQL injection di sort? | `sort_by` dicocokkan ke allowlist; nilai lain → 400. Nilai filter selalu lewat parameter `?`. |
| Kalau server dimatikan saat ada request berjalan? | `srv.Shutdown` menutup listener lalu menunggu request selesai (maks. `http.shutdown_timeout`, default 10 s); DB/Redis ditutup lewat `defer` setelahnya. Ada test-nya. |
| Bagaimana mencegah admin terakhir hilang? | Transaksi mengunci role admin, menerapkan perubahan, lalu menghitung admin aktif; 0 → rollback. Dua admin saling mencopot bersamaan → hanya satu berhasil. |
| Berapa banyak kode ditulis AI? | Jawab jujur sesuai `CONTRIBUTION-LOG.md`. |

## Panduan belajar (urutan yang disarankan)

1. **Alur request:** baca `ARCHITECTURE.md`, lalu ikuti satu request Category dari route sampai repository.
2. **Auth:** `Login` dan `Verify` (sudah ditulis sendiri). Pastikan bisa menjelaskan setiap cabang error.
3. **Transaksi:** `order.go` → `Create`. Gambar di kertas urutan query dan kunci yang diambil.
4. **Concurrency:** baca `TestConcurrentOrdersForLastUnit` dan `TestConcurrentOrdersOppositeItemOrderNoDeadlock`. Coba hapus `FOR UPDATE` di worktree terpisah dan lihat test gagal.
5. **RBAC:** `user.go` → `withAdminGuard`, `user_admin.go` → `ReplaceRolePermissions`.
6. **Latihan menjelaskan:** jawab tabel pertanyaan di atas dengan suara keras tanpa melihat catatan; tandai yang belum lancar.
