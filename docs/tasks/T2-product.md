# T2: Product

Requirement: 10, 11, 12, 16, 17 (JOIN), 18. Pola: salin cara kerja Category, lalu tambahkan relasi dan filter.

## Endpoint (`/api/master/v1/products`)

| Method | Path | Permission |
|---|---|---|
| GET | `` | product.read |
| GET | `/:id` | product.read |
| POST | `` | product.write |
| PUT | `/:id` | product.write |
| DELETE | `/:id` | product.write |

## Request

`{sku, name, description, category_id, price, is_active}`

- `sku`: huruf besar, angka, `-`, 3–32 karakter. Buat validator kustom `sku` di `common/validator`.
- `price`: ≥ 0, bilangan bulat rupiah.
- **Tidak ada field `stock`**: stok hanya berubah lewat T4/T5.

## Response

Memuat `category: {id, name}` dan `stock`.

## Query list

| Param | Aturan |
|---|---|
| `search` | ILIKE pada `name` dan `sku` |
| `category_id` | `OptionalID` |
| `is_active` | `OptionalBool` |
| `min_price`, `max_price` | `OptionalInt64(…, 0)`; `min > max` → `p.Conflict("min_price", …)` |
| `in_stock` | `true` → `stock > 0`, `false` → `stock = 0` |
| `sort_by` | `name`, `sku`, `price`, `stock`, `created_at` (default desc) |

Nama kolom di allowlist harus diberi prefix tabel (`products.name`), karena query memakai JOIN.

## Aturan bisnis

- `category_id` tidak ada → 422 `CATEGORY_NOT_FOUND`. Gunakan FK violation (`entity.ErrInvalidReference`), bukan pre-check.
- SKU duplikat → 409 `SKU_TAKEN`.
- Delete produk yang punya order atau movement → 409 `PRODUCT_IN_USE`. Sarankan nonaktifkan lewat `is_active=false`.

## Acceptance criteria

- [ ] List memakai **JOIN** `categories` (lihat SQL dengan `APP_POSTGRES_LOG_SQL=true`). Siapkan penjelasan kenapa JOIN di sini dan bukan Preload.
- [ ] Semua kombinasi query: kosong, valid, invalid, dan gabungan (`category_id=1&min_price=5000&sort_by=price&sort_order=asc`).
- [ ] Body dengan `stock` → 400.
- [ ] Integration test repository + HTTP seperti category.
