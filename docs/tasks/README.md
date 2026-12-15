# Task Implementasi

Urutan pengerjaan (setiap task membuka jalan untuk task berikutnya):

| Task | Isi | Bergantung pada |
|---|---|---|
| [T1](T1-auth.md) | Auth: register, login, logout, me, `SessionVerifier` | fondasi |
| [T2](T2-product.md) | Product CRUD + query lanjutan + JOIN kategori | T1 (untuk demo HTTP) |
| [T3](T3-customer.md) | Customer CRUD + query | T1 |
| [T4](T4-inventory.md) | Stok masuk/keluar/penyesuaian + ledger | T2 |
| [T5](T5-sales-order.md) | Sales order transaksional, nested response, cancel/complete | T2, T3, T4 |
| [T6](T6-users-rbac.md) | Profil, ganti password, user & role management, revokasi sesi | T1 |

## Cara kerja

1. Baca task dan fitur referensi `app/features/category` + `internal/repository/postgres/category.go`.
2. Tulis kodenya sendiri. Tanya kapan saja: konsep, error, debugging, atau minta contoh potongan kecil.
3. Jalankan `make check` sampai hijau.
4. Minta review ("review T1"). Claude mereview kode dan test, lalu mencatat hasilnya di `docs/CONTRIBUTION-LOG.md`.
5. Commit dengan pesan konvensional, misalnya `feat(auth): add login with redis session`.

## Definition of done (semua task)

- Layer mengikuti `docs/ARCHITECTURE.md`. Usecase tidak meng-import Gin, GORM, atau Redis.
- Semua error usecase berupa `*apperror.Error` dengan kode spesifik fitur.
- Query list memakai `common/query` dan allowlist sort.
- Unit test untuk aturan usecase dan integration test untuk repository/HTTP.
- `make check` lulus.
- Endpoint tercatat di `docs/API.md`, status diperbarui di `docs/PROGRESS.md`.
