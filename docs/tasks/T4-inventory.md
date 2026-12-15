# T4: Inventory

Requirement: 6 (bagian stok), 13. Ini latihan transaksi sebelum T5.

## Endpoint (`/api/inventory/v1`)

| Method | Path | Permission | Body |
|---|---|---|---|
| POST | `/products/:id/stock-in` | inventory.adjust | `{quantity > 0, reason}` |
| POST | `/products/:id/stock-out` | inventory.adjust | `{quantity > 0, reason}` (rusak, hilang, dll.) |
| POST | `/products/:id/adjustments` | inventory.adjust | `{counted_stock >= 0, reason}`: hasil stock opname; sistem menghitung selisihnya |
| GET | `/stock-movements` | inventory.read | query `product_id`, `type`, `date_from`, `date_to`, `sort_by=created_at`, pagination |
| GET | `/products/:id/stock-movements` | inventory.read | riwayat satu produk |

## Aturan bisnis

Satu transaksi (`TxManager.WithinTx`) untuk:
1. Update stok secara kondisional dan atomik:
   `UPDATE products SET stock = stock + $delta, updated_at = now() WHERE id = $id AND stock + $delta >= 0 RETURNING stock`.
   - 0 baris dan produk ada → 409 `INSUFFICIENT_STOCK`.
   - Produk tidak ada → 404.
2. Insert `stock_movements` dengan `stock_before = after - delta` dan `stock_after`.
3. Adjustment dengan selisih 0 → 422 `NO_STOCK_CHANGE`. Jangan membuat baris ledger kosong; constraint `quantity_change <> 0` juga akan menolaknya.
4. `reason` wajib untuk stock-out dan adjustment.
5. `created_by` diambil dari principal, bukan dari body.

## Acceptance criteria

- [ ] Stock-out melebihi stok → 409; stok dan ledger tidak berubah.
- [ ] 20 goroutine stock-out 1 unit pada stok 10 → tepat 10 sukses, stok akhir 0, 10 baris ledger.
- [ ] Query rekonsiliasi di `docs/DATABASE.md` = 0 baris setelah semua test.
- [ ] Riwayat menampilkan `created_by: {id, name}` (nested).
