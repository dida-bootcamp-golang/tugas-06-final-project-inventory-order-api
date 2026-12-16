# Kontrak API

Konvensi path mengikuti `CONTRACT.md` dosen: `/api/{module}/v1/{resource}`.

## Envelope

Sukses:
```json
{
  "meta": { "log_code": "01a27ab0-...", "code": "SUCCESS", "title": "Success",
            "message": "category created", "time": "2026-12-16T10:00:00+07:00", "error": null },
  "data": { "id": 1, "name": "Alat Tulis", "description": "", "created_at": "...", "updated_at": "..." }
}
```

Error (`data` selalu `null`):
```json
{
  "meta": { "log_code": "...", "code": "VALIDATION_ERROR", "title": "Bad Request",
            "message": "validation failed", "time": "...",
            "error": { "code": "VALIDATION_ERROR", "details": [ { "field": "name", "message": "must not be blank" } ] } },
  "data": null
}
```

List: `data = { "items": [...], "pagination": { "total_data", "limit", "total_pages", "current_page" } }`.

- `log_code` sama dengan header `X-Request-ID`, dan dipakai untuk mencari baris log yang sesuai.
- Perbedaan dengan boilerplate:
  - `meta.error` berupa objek, bukan string. Ini mengikuti materi pertemuan 6 hal. 12.
  - `rc_code` tidak dipakai.
  - Pagination memakai `total_pages` (bilangan bulat) seperti di `CONTRACT.md`. Struct dosen memakai `total_page` float.

## Status dan kode error

| HTTP | Kode | Kapan |
|---|---|---|
| 400 | `VALIDATION_ERROR` | body/path tidak valid, JSON rusak, field tidak dikenal |
| 400 | `INVALID_QUERY_PARAMETER` | query parameter tidak valid |
| 401 | `UNAUTHORIZED`, `TOKEN_EXPIRED`, `SESSION_REVOKED` | tidak login, token salah/kedaluwarsa, sesi dicabut |
| 403 | `FORBIDDEN` | login tetapi tidak punya permission |
| 404 | `NOT_FOUND`, `<RESOURCE>_NOT_FOUND` | route atau resource tidak ada |
| 405 | `METHOD_NOT_ALLOWED` | method salah |
| 409 | `EMAIL_TAKEN`, `CATEGORY_NAME_TAKEN`, `CATEGORY_IN_USE`, `SKU_TAKEN`, `PRODUCT_IN_USE`, `CUSTOMER_EMAIL_TAKEN`, `CUSTOMER_HAS_ORDERS`, `INSUFFICIENT_STOCK`, `INVALID_ORDER_STATE` | konflik data/keadaan |
| 422 | `CATEGORY_NOT_FOUND`, `CUSTOMER_NOT_FOUND`, `CUSTOMER_INACTIVE`, `PRODUCT_NOT_FOUND`/`PRODUCT_INACTIVE` (order, dengan `items[i].product_id`), `NO_STOCK_CHANGE`, `STOCK_LIMIT_EXCEEDED`, `AMOUNT_OVERFLOW`, `INVALID_CURRENT_PASSWORD`, `CANNOT_DEACTIVATE_SELF`, `LAST_ADMIN`, `ADMIN_ROLE_LOCKED`, `UNKNOWN_CODE` | format valid tetapi melanggar aturan bisnis |
| 500 | `INTERNAL_ERROR` | error tak terduga (detail hanya di log) |
| 503 | `SERVICE_UNAVAILABLE` | Postgres/Redis tidak tersedia; auth gagal secara aman |

## Query parameter list (aturan umum, `common/query`)

| Kondisi | Perilaku |
|---|---|
| parameter tidak ada | default (atau tanpa filter) |
| parameter kosong / hanya spasi | sama dengan tidak ada |
| nilai tidak valid | 400 `INVALID_QUERY_PARAMETER`, semua kesalahan dilaporkan sekaligus |
| parameter diulang (`page=1&page=2`) | 400 |
| parameter tidak dikenal | diabaikan |
| `page` | default 1, rentang 1–1.000.000 |
| `limit` | default 10, rentang 1–100 |
| `search` | di-trim, maksimal 100 karakter; `%` dan `_` dicocokkan apa adanya; selalu lewat parameter `?` |
| `sort_by` | hanya nilai di allowlist per endpoint |
| `sort_order` | `asc` / `desc` (tidak peka huruf besar/kecil) |
| urutan | selalu ditambah `id` sebagai tie-breaker, sehingga hasilnya deterministik |
| halaman melewati data | 200 dengan `items: []` dan pagination yang benar |

## Endpoint

Semua endpoint di bawah terimplementasi dan teruji (integration test + koleksi Bruno/Postman). Spesifikasi lengkap: `api/openapi.json`.

| Method & path | Permission | Catatan |
|---|---|---|
| `GET /healthz`, `GET /readyz` | – | hidup; Postgres + Redis siap atau 503 |
| `POST /api/auth/v1/register` | – | `{name, email, password 8–72 byte}` → 201, role `viewer` |
| `POST /api/auth/v1/login` | – | → `access_token`, `expires_in`, `user` (roles, permissions) |
| `POST /api/auth/v1/logout`, `GET /api/auth/v1/me` | login | logout menghapus sesi Redis |
| `GET/POST /api/master/v1/categories`, `GET/PUT/DELETE …/:id` | category.read / category.write | `sort_by`: name, created_at, updated_at |
| `GET/POST /api/master/v1/products`, `GET/PUT/DELETE …/:id` | product.read / product.write | filter `search, category_id, is_active, min_price, max_price, in_stock`; `sort_by`: name, sku, price, stock, created_at. Stok **tidak** bisa diubah dari sini |
| `GET/POST /api/master/v1/customers`, `GET/PUT …/:id` | customer.read / customer.write | filter `search, is_active` |
| `DELETE /api/master/v1/customers/:id` | customer.delete | 409 `CUSTOMER_HAS_ORDERS` |
| `POST /api/inventory/v1/products/:id/stock-in` \| `stock-out` \| `adjustments` | inventory.adjust | `{quantity, reason}` / `{counted_stock, reason}` → 201, satu baris ledger |
| `GET /api/inventory/v1/stock-movements`, `GET …/products/:id/stock-movements` | inventory.read | filter `type, date_from, date_to` (tanggal WIB; `date_to` tanpa jam = sampai akhir hari) |
| `POST /api/sales/v1/orders` | order.create | satu transaksi: kunci produk, cek stok, simpan order + item + histori + ledger |
| `GET /api/sales/v1/orders`, `GET …/:id` | order.read | filter `search, status, customer_id, date_from, date_to`; detail nested (customer, items, histori) |
| `POST /api/sales/v1/orders/:id/complete` | order.complete | hanya dari `confirmed` |
| `POST /api/sales/v1/orders/:id/cancel` | order.cancel | `{reason}`; stok dikembalikan; hanya dari `confirmed` |
| `GET/PUT /api/users/v1/profile`, `PUT …/profile/password` | login | ganti password mencabut sesi |
| `GET /api/users/v1/users`, `GET …/users/:id` | user.read | filter `search, role, is_active` |
| `PATCH /api/users/v1/users/:id/status`, `PUT …/users/:id/roles` | user.manage | admin terakhir dilindungi; sesi user dicabut |
| `GET /api/users/v1/roles`, `PUT …/roles/:id/permissions` | role.read / role.manage | role `admin` terkunci; sesi semua anggota role dicabut |

## Koleksi API (Bruno, Postman, OpenAPI)

Ketiganya dibuat dari satu daftar langkah di `scripts/gen-api.py` (jalankan ulang setelah mengubah endpoint): `api/openapi.json`, `api/postman/`, `api/bruno/`. Koleksi berjalan berurutan sebagai satu alur end-to-end (login → master → stok → order → user → delete → logout) dan menyimpan token serta id secara otomatis.

- Password admin **tidak** disimpan di file: di Postman isi variabel environment `adminPassword` (secret), di Bruno isi secret `adminPassword` di environment `local`.
- `scripts/run-collections.sh` menjalankan kedua koleksi (via `npx newman` dan `npx @usebruno/cli`) terhadap binary asli di port 8091, database `*_test`, Redis DB 15. Data development tidak tersentuh.
- Langkah "Replace role permissions (unchanged)" menulis ulang permission role `viewer` dengan nilai yang sama; efek sampingnya semua sesi viewer dicabut.

Route yang dilindungi diverifikasi oleh auth usecase (`Verify`): JWT, sesi Redis, lalu `security_version` dan `is_active` di PostgreSQL. Redis atau PostgreSQL gagal → 503 (fail closed).
