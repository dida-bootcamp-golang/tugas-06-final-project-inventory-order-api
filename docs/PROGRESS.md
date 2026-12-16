# Progres

Status: **Planned**, **Implemented** (kode ada), **Tested** (test otomatis lulus), **Verified** (dijalankan ke Postgres/Redis asli, hasil dicatat di `TESTING.md`), **Blocked**, **Deferred**.

Terakhir diperbarui: 2026-12-16 (akhir eksekusi otonom).

## Checkpoint (dipakai untuk melanjutkan sesi)

- **Milestone sekarang:** dipublikasikan dan dirilis. Teknis selesai; menunggu review dan kontribusi pemilik project.
- **Repository publik:** https://github.com/dida-bootcamp-golang/tugas-06-final-project-inventory-order-api
- **Rilis:** `v1.0.0` di https://github.com/dida-bootcamp-golang/tugas-06-final-project-inventory-order-api/releases/tag/v1.0.0 (aset: `final-project-inventory-order-api.zip` + `.sha256`). Checksum dicatat di catatan rilis, bukan di dalam repo, karena ZIP berisi repo ini sendiri.
- **CI:** GitHub Actions lulus di Linux (Postgres 17 + Redis 7 service container): 152 PASS, 0 FAIL, 0 SKIP. Run pertama gagal dan menemukan bug nyata (timestamp category `Create`), sudah diperbaiki.
- **Verifikasi lokal:** `make check` exit 0; integration 152 PASS, 0 race; verify-auth 23/23; outage 15/15; Bruno + Postman 54/54; OpenAPI 40 = 40 route; graceful shutdown terbukti.
- **Blocker teknis:** tidak ada. Keterbatasan: rate limit login belum ada (tugas B1), keunikan email customer case-insensitive hanya di level aplikasi (tugas B2).
- **Belum (butuh pemilik project):** `docs/OWNER-REVIEW.md`, latihan `docs/MENTOR-GUIDE.md`, konsultasi mentor, submission. Requirement 24–26 tetap pending. URL repo boleh dipakai untuk submission, tetapi kesiapan akademik belum dikonfirmasi.

## Fitur

| Area | Status | Dikerjakan oleh | Bukti |
|---|---|---|---|
| Config, infra Docker, migration, seeder | Verified | Claude | `TESTING.md`: up/down/up dan seed 2× di DB sementara |
| Fondasi common + middleware + TxManager | Verified | Claude | unit + integration test |
| Category (fitur referensi) | Verified | Claude | repository + HTTP integration |
| Health/readiness + graceful shutdown | Verified | Claude | curl + SIGTERM; drain request in-flight dibuktikan `TestGracefulShutdownDrainsInFlightRequest` |
| T1 Auth | Verified | Login + Verify: **User** (dipandu); sisanya Claude | verify-auth 23/23, outage 15/15 |
| T2 Product | Verified | **Claude (otonom)** | `product_integration_test.go`, `product_api_integration_test.go`, koleksi |
| T3 Customer | Verified | **Claude (otonom)** | `customer_integration_test.go`, `customer_api_integration_test.go`, koleksi |
| T4 Inventory | Verified | **Claude (otonom)** | `inventory_integration_test.go` (concurrency, ledger), koleksi |
| T5 Sales Order (transaksi) | Verified | **Claude (otonom)** | `order_integration_test.go` (rollback, concurrency, deadlock), koleksi |
| T6 Profile, User & Role | Verified | **Claude (otonom)** | `user_integration_test.go`, `users_api_integration_test.go`, uji mutasi |
| OpenAPI + Bruno + Postman | Verified | **Claude (otonom)** | `scripts/run-collections.sh` exit 0 |
| CI GitHub Actions | Verified | Claude | workflow `ci` lulus di GitHub (Linux): gofmt, vet, build, unit race, integration race (gagal jika ada SKIP) |
| Rate limit login | Deferred | | risiko tercatat di `SECURITY.md` |
| Suppliers / purchase order | Deferred | | di luar cakupan inti |

## Traceability 27 requirement (`tugas final project.pdf`)

Status teknis dan kesiapan akademik dipisah. "Verified" = dijalankan ke Postgres/Redis asli dan hasilnya tercatat.

| # | Requirement | Status | Bukti |
|---|---|---|---|
| 1 | Boilerplate golang | Verified | layout turunan `micro_users@1c6e259`; `go build` |
| 2 | `common` untuk config, handler, helper | Verified | `common/config`, `common/handler/api`, `common/{apperror,validator,query,logger,reqctx}` |
| 3 | Init config di package main | Verified | `main.go` → `run` → `config.Load`; config salah → exit 1 |
| 4 | Folder route untuk grouping | Verified | `app/route/` |
| 5 | Grouping path, versi API, DI | Verified | `/api/{auth,master,inventory,sales,users}/v1`; constructor di `app/route/*.go` |
| 6 | Transaksi, min. 3 tabel berelasi | Verified | order create menulis `orders`, `order_items`, `order_status_histories`, `products`, `stock_movements` dalam 1 transaksi; `TestCreateOrderFailureAfterPartialWritesRollsBack` |
| 7 | Login, JWT, simpan di cache by id | Verified | `auth:session:{user_id}`; verify-auth (PTTL ≈ 15 menit) |
| 8 | Middleware session JWT + Redis | Verified | `app/middleware/auth.go` + `Verify`; outage-check |
| 9 | Registrasi tanpa middleware | Verified | `app/route/auth.go` |
| 10 | CRUD master lewat middleware + role | Verified | category/product/customer dengan permission RBAC; test 401/403 per role |
| 11 | Response JSON konsisten | Verified | envelope `meta`/`data` dicek di semua test HTTP dan di 54 request koleksi (`meta.code`) |
| 12 | Validasi bisnis (custom/bind) | Verified | validator `notblank`, `sku`, `phone`; aturan usecase (stok, status order, admin terakhir) |
| 13 | Logging trace error & success | Implemented | access log + log usecase `op=` + `request_id`; log diperiksa bebas password/token |
| 14 | Clean architecture | Implemented | `docs/ARCHITECTURE.md`; entity tanpa import framework |
| 15 | DI di setiap layer | Implemented | constructor `New...`, interface didefinisikan di sisi pemakai |
| 16 | Layer handler, usecase, repository | Implemented | `app/features/*/{handler,usecase,dto}`, `internal/repository` |
| 17 | Response nested (Preload/mapping) | Verified | detail order: customer, items.product, histori, user (`GetDetail` + Preload) |
| 18 | DTO response; model tidak di usecase; mapping di repository | Implemented | usecase hanya memakai `internal/entity` |
| 19 | Golang | Verified | |
| 20 | Gin | Verified | |
| 21 | PostgreSQL | Verified | |
| 22 | Redis | Verified | sesi, readyz, outage |
| 23 | Migration + seed | Verified | up/down/up + seed idempotent di DB sementara |
| 24 | Tidak full AI | **Berisiko** | sebagian besar kode ditulis AI; lihat `CONTRIBUTION-LOG.md` |
| 25 | Bisa menjelaskan | **Belum** | butuh latihan pemilik project dengan `MENTOR-GUIDE.md` |
| 26 | Konsultasi mentor | **Belum** | pertanyaan di bawah |
| 27 | ZIP ke LMS | **ZIP terlampir di rilis v1.0.0, belum disubmit ke LMS** | https://github.com/dida-bootcamp-golang/tugas-06-final-project-inventory-order-api/releases/tag/v1.0.0; submission menunggu no. 24–26 |

## Pertanyaan untuk mentor

1. Apakah boleh menyimpan JWT lengkap di Redis (sesuai bunyi tugas), atau lebih disukai hash token saja?
2. Apakah perbaikan boilerplate (format `meta.error` objek, `(T, error)` sebagai pengganti `MetaUsecaseResponse`) bisa diterima?
3. Query parameter invalid dijawab 400 (bukan fallback seperti di materi). Apakah sudah sesuai harapan?
4. Porsi bantuan AI: T2–T6 ditulis AI saat eksekusi otonom. Bagaimana sebaiknya ini dinyatakan, dan bagian mana yang perlu ditulis ulang sendiri?
