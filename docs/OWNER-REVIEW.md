# Checklist Review Pemilik Project

Sebagian besar kode ditulis AI (lihat `CONTRIBUTION-LOG.md`). Sebelum submit, pemilik project perlu membaca dan memahami kode ini. Urutan berdasarkan prioritas: yang paling mungkin ditanyakan mentor dan paling berisiko jika salah dipahami.

Centang hanya setelah bisa menjelaskan bagian itu tanpa membaca catatan. Catat di `CONTRIBUTION-LOG.md` jika mengubah atau menulis ulang sesuatu.

## Prioritas 1: wajib sebelum review mentor

- [ ] `app/features/order/usecase/order.go` → `Create`: urutan langkah di dalam transaksi, dan kenapa harga diambil dari DB.
- [ ] `internal/repository/postgres/order.go` → `LockProducts` (`FOR UPDATE ORDER BY id`), `transition` (`WHERE status = 'confirmed'`).
- [ ] `internal/repository/postgres/inventory.go` → `ChangeStock`: kenapa syarat `stock + ? >= 0` ada di `UPDATE`, bukan dicek di Go.
- [ ] `internal/repository/postgres/postgres.go` → `WithinTx`, `conn`: bagaimana repository "ikut" transaksi lewat `context`.
- [ ] `app/features/order/usecase/order_integration_test.go`: cara test rollback (test double `failingStock`) dan test concurrency.
- [ ] `app/middleware/auth.go` + `verify.go`: alur 401/403/503.
- [ ] Jalankan sendiri `make check` dan `scripts/run-collections.sh`; pastikan hasilnya sama dengan `TESTING.md`.

## Prioritas 2: sebaiknya dipahami

- [ ] `app/features/user/usecase/user.go` → `withAdminGuard`, `ReplaceRolePermissions`, `revoke` (best effort setelah commit).
- [ ] `internal/repository/postgres/user_admin.go`: semua query yang menaikkan `security_version`.
- [ ] `app/features/inventory/usecase` → `Adjust`: kunci baris, hitung delta, delta 0 → 422.
- [ ] `internal/repository/postgres/product.go`: query `INSERT … RETURNING` dengan join kategori; `mapError` (kode SQLSTATE 23505/23503/22003).
- [ ] `common/query`: allowlist `sort_by`, kenapa nilai invalid → 400.
- [ ] DTO order: `unique=ProductID`, `dive`, batas qty.

## Prioritas 3: pengetahuan umum

- [ ] Struktur folder dan aturan dependency (`ARCHITECTURE.md`).
- [ ] Skema dan constraint (`DATABASE.md`), terutama `order_items.subtotal` CHECK dan `ON DELETE RESTRICT`.
- [ ] `scripts/gen-api.py`: koleksi Bruno/Postman dibuat otomatis dari satu daftar.
- [ ] Customer, Product, Category CRUD: pola sama, cukup pahami satu.

## Keputusan yang perlu diambil pemilik project

- [ ] Bagian mana yang akan ditulis ulang sendiri agar requirement no. 24 terpenuhi (saran: satu endpoint utuh, misalnya `Cancel` order, atau T3 Customer).
- [ ] Menghapus folder rollback kredensial lama `~/Backups/fp-cred-rollback-20261216-062816/` (berisi password lama yang sudah tidak berlaku).
- [ ] Rate limit login: tetap ditunda atau diimplementasikan.
- [ ] Apakah akan membuat remote Git (CI belum pernah dijalankan).
- [ ] Konsultasi mentor (pertanyaan di `PROGRESS.md`).
