# T5: Sales Order (inti transaksi)

Requirement: 6, 17, 18. Bagian ini yang paling banyak ditanyakan saat code review.

## Endpoint (`/api/sales/v1/orders`)

| Method | Path | Permission | Catatan |
|---|---|---|---|
| POST | `` | order.create | `{customer_id, notes?, items: [{product_id, quantity}]}` → 201 detail nested |
| GET | `` | order.read | list ringan + `customer: {id, name}` |
| GET | `/:id` | order.read | detail nested lengkap |
| POST | `/:id/complete` | order.complete | `confirmed` → `completed` |
| POST | `/:id/cancel` | order.cancel | `{reason}`; `confirmed` → `cancelled`; stok dikembalikan |

## Validasi format (DTO)

- `items`: 1–50 baris (`min=1,max=50,dive`).
- `quantity`: 1–1000.
- `product_id` unik dalam satu request (`unique=ProductID`).
- **Tidak ada** field harga atau total: harga diambil dari DB.

## Transaksi CreateOrder (satu `WithinTx`)

1. Customer ada dan aktif. Tidak ada → 422 `CUSTOMER_NOT_FOUND`; nonaktif → 422 `CUSTOMER_INACTIVE`.
2. Ambil semua produk dengan satu query `WHERE id IN ?`. Ada yang tidak ditemukan → 422 `PRODUCT_NOT_FOUND`; nonaktif → 422 `PRODUCT_INACTIVE` (sebutkan id-nya di `details`).
3. Hitung `subtotal = qty × price` dan `total` di entity (fungsi murni, unit test). Gunakan `int64` dan cek overflow.
4. Insert `orders` (status `confirmed`) + `order_items` + `order_status_histories` (`from_status` NULL → `confirmed`).
5. Untuk setiap item, **diurutkan berdasarkan `product_id`** (urutan lock konsisten mencegah deadlock): update stok kondisional seperti T4 dengan `delta = -qty`. 0 baris → 409 `INSUFFICIENT_STOCK` dengan detail product_id.
6. Insert `stock_movements` type `sale` dengan `order_id`.
7. Commit, lalu muat detail dengan Preload dan kembalikan response.

Strategi konkurensi: update kondisional (langkah 5) mengunci baris produk sampai commit. Order lain yang menyentuh produk sama menunggu, lalu membaca stok terbaru, sehingga stok tidak bisa oversell. Siapkan penjelasan perbandingannya dengan `SELECT ... FOR UPDATE` untuk presentasi.

## Cancel (satu `WithinTx`)

1. `UPDATE orders SET status='cancelled', cancelled_at=now() WHERE id=? AND status='confirmed'`.
   - 0 baris + order ada → 409 `INVALID_ORDER_STATE`.
   - Order tidak ada → 404.
2. Untuk setiap item: stok `+qty`, movement `sale_cancel`. Unique index `stock_movements_order_once_key` menjamin stok tidak dikembalikan dua kali.
3. Insert history.

## Detail nested (Preload)

```json
{ "id", "order_number", "status", "total_amount", "notes", "ordered_at", "completed_at", "cancelled_at",
  "customer": {"id","name"}, "created_by": {"id","name"},
  "items": [{"id","quantity","unit_price","subtotal","product": {"id","sku","name","category": {"id","name"}}}],
  "status_history": [{"from_status","to_status","reason","changed_by": {"id","name"},"changed_at"}] }
```

Preload: `Customer`, `CreatedBy`, `Items.Product.Category`, `StatusHistories.ChangedBy`. Mapping model → entity dilakukan di repository.

## List

- Filter: `status`, `customer_id`, `date_from`/`date_to` (atas `ordered_at`, zona Asia/Jakarta).
- `search`: `order_number` atau nama customer, memakai JOIN customers.
- `sort_by`: `ordered_at` (default desc), `total_amount`.

## Acceptance criteria (integration test)

- [ ] Sukses: stok berkurang, ledger tercatat, total benar, response nested lengkap.
- [ ] **Rollback karena aturan bisnis:** item ke-2 stoknya kurang → 409; stok item ke-1 tidak berubah; tidak ada baris order/item/movement/history baru.
- [ ] **Rollback setelah write:** di test, bungkus `StockMovementRepository` asli dengan fake yang mengembalikan error pada pemanggilan ke-2. Hasilnya: tidak ada order/item/movement, dan stok kembali ke semula. Jangan membuat endpoint khusus untuk ini.
- [ ] Konkurensi: 10 goroutine memesan produk dengan stok 1 (`KNT-GNT-001` di seed) → tepat 1 sukses, 9 mendapat 409.
- [ ] Cancel dua kali → yang kedua 409; stok hanya bertambah sekali.
- [ ] Complete lalu cancel → 409.
- [ ] Harga di body diabaikan, atau lebih tepatnya ditolak sebagai field tak dikenal.
- [ ] Query rekonsiliasi ledger = 0 baris.
