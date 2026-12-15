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
| 409 | `CONFLICT`, `CATEGORY_NAME_TAKEN`, `CATEGORY_IN_USE`, `INSUFFICIENT_STOCK`, `INVALID_ORDER_STATE` | konflik data/keadaan |
| 422 | kode aturan bisnis | input valid secara format tetapi melanggar aturan bisnis (mis. produk nonaktif) |
| 429 | `TOO_MANY_REQUESTS` | rate limit login |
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

Status: ✅ terimplementasi dan teruji, 🗓 direncanakan (lihat `docs/tasks/`).

| | Method & path | Permission | Catatan |
|---|---|---|---|
| ✅ | `GET /healthz` | – | proses hidup |
| ✅ | `GET /readyz` | – | Postgres + Redis siap, atau 503 |
| ✅ | `GET /api/master/v1/categories` | category.read | `search` (name, description); `sort_by`: `name`, `created_at` (default, desc), `updated_at` |
| ✅ | `GET /api/master/v1/categories/:id` | category.read | |
| ✅ | `POST /api/master/v1/categories` | category.write | `{name: 1–100, wajib, tidak kosong; description: ≤1000}` → 201 |
| ✅ | `PUT /api/master/v1/categories/:id` | category.write | body sama dengan POST |
| ✅ | `DELETE /api/master/v1/categories/:id` | category.write | 409 `CATEGORY_IN_USE` jika masih punya produk |
| 🗓 | `POST /api/auth/v1/register`, `login`; `POST logout`, `GET me` | –; login | T1 |
| 🗓 | `/api/master/v1/products` | product.* | T2 |
| 🗓 | `/api/master/v1/customers` | customer.* | T3 |
| 🗓 | `/api/inventory/v1/...` | inventory.* | T4 |
| 🗓 | `/api/sales/v1/orders` | order.* | T5 |
| 🗓 | `/api/users/v1/profile`, `users`, `roles` | login; user.*, role.* | T6 |

Saat ini route yang dilindungi mengembalikan 503 `SERVICE_UNAVAILABLE`, karena `main.go` masih memasang `middleware.NotConfiguredVerifier` sampai T1 selesai. Perilakunya fail closed, bukan bypass.
