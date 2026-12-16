# Checklist Review dan Kontribusi Pemilik Project

Kode T2–T6 ditulis AI (Claude) secara otonom dan **belum direview pemilik project** (lihat `CONTRIBUTION-LOG.md`). Dokumen ini berisi dua hal:

1. **Checklist belajar:** apa yang perlu dipahami, di mana letaknya, dan pertanyaan untuk menguji diri sendiri.
2. **Tugas implementasi:** pekerjaan teknis nyata yang bisa dikerjakan sendiri dan dicatat sebagai kontribusi pemilik.

Centang sebuah item hanya jika bisa menjelaskannya **tanpa membaca catatan**. Requirement 24–26 tetap *pending* sampai kontribusi, pemahaman, dan konsultasi mentor benar-benar terjadi.

## A. Checklist belajar

Untuk setiap topik: baca kodenya, jalankan test yang disebut (`go test -tags integration -race -count=1 -run <Nama> <paket>` dengan env dari `make test-integration`), lalu jawab pertanyaannya.

### 1. Product: JOIN, filter, sort, pagination
- Kode: `internal/repository/postgres/product.go` → `productColumns`, `List`, `scanProduct`. Lalu `postgres.go` → `orderBy`, `likePattern`; dan `common/query`.
- Test: `product_integration_test.go`, `product_api_integration_test.go`.
- [ ] Kenapa `List` menghitung `total` dengan query terpisah dari query halaman?
- [ ] Kenapa tie-breaker di `orderBy` menjadi `p.id`, bukan `id`, saat sort memakai kolom berawalan `p.`?
- [ ] Bagaimana `search=50%` dicegah menjadi wildcard (`likePattern`)?
- [ ] Kenapa `sort_by` yang tidak dikenal menghasilkan 400, bukan diabaikan?

### 2. Customer: email nullable dan unik
- Kode: `app/features/customer/usecase/customer.go` → `normalize`; `internal/repository/postgres/customer.go` → `Create`, `Update`; `migrations/00003_master_data.sql` → `customers_email_key`.
- [ ] Kenapa email kosong disimpan sebagai `NULL`, dan kenapa unique index-nya memakai `WHERE email IS NOT NULL`?
- [ ] Keunikan email bergantung pada lowercase di usecase. Apa yang terjadi jika baris dimasukkan langsung lewat SQL dengan huruf besar? (Lihat tugas B2.)
- [ ] Kenapa `Create` memakai `INSERT ... RETURNING` mentah, bukan `db.Create` GORM? (Petunjuk: `default:true` dan `is_active=false`.)

### 3. Inventory: update atomik
- Kode: `internal/repository/postgres/inventory.go` → `ChangeStock`, `LockStock`, `InsertMovement`; `app/features/inventory/usecase/inventory.go` → `apply`, `Adjust`, `record`.
- Test: `TestConcurrentStockOutNeverOversells`, `TestConcurrentAdjustmentsStayConsistent`, `TestStockOverflowIsRejected`.
- [ ] Kenapa `WHERE stock + ? >= 0` harus ada di dalam `UPDATE`, bukan cek `if stock >= qty` di Go?
- [ ] Kenapa `Adjust` memakai `LockStock` (`FOR UPDATE`) lebih dulu, sedangkan stock-in/out tidak?
- [ ] Bagaimana `stock_before`/`stock_after` di ledger membuktikan tidak ada update yang hilang?

### 4. Sales Order: create dan rollback
- Kode: `app/features/order/usecase/order.go` → `Create`, `moveStock`; `internal/repository/postgres/postgres.go` → `WithinTx`, `conn`; `internal/entity/order.go` → `PriceLines`.
- Test: `TestCreateOrderFailureAfterPartialWritesRollsBack` (test double `failingStock`), `TestCreateOrderInsufficientStockRollsBackEverything`.
- [ ] Bagaimana repository tahu harus memakai transaksi, padahal `tx` tidak dioper sebagai parameter?
- [ ] Sebutkan semua tabel yang ditulis `Create`, dan apa yang tersisa jika movement kedua gagal.
- [ ] Kenapa harga diambil dari baris produk yang dikunci, bukan dari request?
- [ ] Kenapa detail order dibaca ulang **di dalam** transaksi?

### 5. Pengurangan stok bersamaan
- Kode: `internal/repository/postgres/order.go` → `LockProducts`.
- Test: `TestConcurrentOrdersForLastUnit`, `TestConcurrentOrdersOppositeItemOrderNoDeadlock`.
- [ ] Gambarkan timeline dua transaksi yang memperebutkan unit terakhir.
- [ ] Kenapa `ORDER BY id` pada `FOR UPDATE` mencegah deadlock?
- [ ] Latihan: di worktree terpisah, hapus `ORDER BY id` atau `FOR UPDATE`, lalu jalankan test. Apa yang gagal?

### 6. Pembatalan order dan transisi status
- Kode: `order.go` (usecase) → `Complete`, `Cancel`; `internal/repository/postgres/order.go` → `transition`, `Lines`.
- Test: `TestCancelRestoresStockOnce`, `TestCompleteThenCancelIsRejected`, `TestConcurrentTransitionsOnlyOneWins`.
- [ ] Kenapa `UPDATE ... WHERE status = 'confirmed'` cukup untuk mencegah pembatalan ganda tanpa `SELECT ... FOR UPDATE`?
- [ ] Bagaimana `transition` membedakan 404 (order tidak ada) dan 409 (status salah)?

### 7. Agregasi permission RBAC
- Kode: `internal/repository/postgres/user.go` → `userSelect` (`string_agg(DISTINCT p.code ...)`), `splitCodes`; `app/middleware/auth.go` → `RequirePermission`.
- [ ] Kenapa `DISTINCT` diperlukan jika user punya dua role yang sama-sama memiliki `product.read`?
- [ ] Kenapa permission di principal diambil dari sesi Redis (saat login), dan apa akibatnya ketika permission role berubah?

### 8. Proteksi admin terakhir
- Kode: `app/features/user/usecase/user.go` → `withAdminGuard`, `SetStatus`, `ReplaceRoles`; `user_admin.go` → `LockAdminRole`, `CountActiveAdmins`.
- Test: `TestLastAdminUnderConcurrency`, `TestLastAdminIsProtected`.
- [ ] Kenapa menghitung admin **sebelum** perubahan tidak aman di bawah concurrency?
- [ ] Apa yang dikunci `LockAdminRole`, dan kenapa itu membuat dua request "saling mencopot" berjalan bergantian?

### 9. Invalidasi `security_version`
- Kode: `user_admin.go` → `SetPassword`, `SetActive`, `ReplaceRoles`, `ReplaceRolePermissions`; `user.go` → `revoke`; `app/features/auth/usecase/verify.go`.
- Test: `TestRevocationHoldsWhenRedisDeleteFails` (3 kasus), `TestRoleChangesRevokeSessions`.
- [ ] Kenapa versi dinaikkan di transaksi yang sama, sedangkan `DEL` Redis dilakukan setelah commit?
- [ ] Jika `DEL` gagal, langkah `Verify` mana yang tetap menolak token lama?

## B. Tugas implementasi untuk pemilik project

Semua tugas di bawah adalah pekerjaan teknis nyata dengan test, bukan penulisan ulang kosmetik. Kerjakan di branch sendiri, jalankan `make check`, lalu catat di `CONTRIBUTION-LOG.md` sebagai **User**, termasuk bantuan AI yang dipakai (jika ada).

| # | Tugas | Kenapa bernilai | Bukti selesai |
|---|---|---|---|
| B1 | **Rate limit login** (keterbatasan yang sudah tercatat): counter Redis per email+IP, misalnya 5 kali gagal per 15 menit → 429 `TOO_MANY_REQUESTS`; reset saat login berhasil; Redis mati → fail closed (503) seperti auth lainnya | menutup risiko keamanan yang terdokumentasi; menyentuh Redis, usecase, error mapping | unit test (fake store) + integration test; `docs/SECURITY.md` dan `API.md` diperbarui |
| B2 | **Migration 00005:** ganti `customers_email_key` menjadi unique index pada `lower(email) WHERE email IS NOT NULL` | pertahanan berlapis: keunikan tidak lagi bergantung pada normalisasi di usecase | test repository yang memasukkan email berhuruf besar langsung dan mengharapkan duplikat; migration down/up berhasil |
| B3 | **Test matriks RBAC HTTP:** satu table-driven test berisi (role × endpoint → status) untuk viewer, sales, warehouse, admin | membuktikan sendiri matriks di `DATABASE.md`; memaksa memahami route + permission | test lulus; sengaja ubah satu permission di route dan pastikan test gagal |
| B4 | **Subcommand `reconcile`:** `go run . reconcile` mencetak produk yang `stock`-nya tidak sama dengan jumlah ledger dan baris ledger yang rantainya putus; exit 1 jika ada | alat operasional nyata untuk ledger; memakai repository dan SQL agregasi | test integration dengan data rusak yang dibuat sengaja di DB test |
| B5 | **Implementasi ulang `Cancel` order secara mandiri** (latihan, dinyatakan jujur): hapus isi method di branch sendiri, tulis ulang dari pemahaman sendiri, lalu jalankan test order yang ada | test yang ada menjadi spesifikasi; membuktikan pemahaman transaksi + transisi status | semua test order lulus; perbedaan dengan versi AI dijelaskan di contribution log |

Saran urutan: B3 (paling cepat memberi pemahaman), lalu B1 atau B2, lalu B5 sebelum review mentor.

## C. Keputusan yang perlu diambil pemilik project

- [ ] Hapus `~/Backups/fp-cred-rollback-20261216-062816/`. Isinya `.env` dengan password Postgres/Redis lama (sudah ditolak server) dan `config.json` lama. **Perhatian:** `jwt.secret` di file itu sama dengan secret yang **masih aktif**. Folder ini tidak dibutuhkan untuk pemulihan; menghapusnya juga menghapus satu salinan secret aktif.
- [ ] Apakah akan membuat remote Git (CI belum pernah dijalankan).
- [ ] Topik konsultasi mentor (pertanyaan di `PROGRESS.md`), termasuk cara menyatakan porsi bantuan AI.
