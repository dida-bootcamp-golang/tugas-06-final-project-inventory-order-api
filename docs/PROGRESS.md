# Progres

Status: **Planned**, **Implemented** (kode ada), **Tested** (test otomatis lulus), **Verified** (dijalankan ke Postgres/Redis asli, hasil dicatat di `TESTING.md`), **Blocked**, **Deferred**.

Terakhir diperbarui: 2026-12-16.

## Fitur

| Area | Status | Dikerjakan oleh | Bukti |
|---|---|---|---|
| Config (Viper + env + validasi) | Verified | Claude | `common/config/config_test.go`; dipakai dengan `config.json` lokal |
| Infrastruktur Docker (`fp-inventory-*`) | Verified | Claude | `docker compose up --wait` sehat; port 55432/56379 hanya di 127.0.0.1 |
| Migration 00001–00004 + RBAC reference | Verified | Claude | up → reset → up berhasil di DB dev; DB test dibuat ulang tiap test |
| Seeder development | Verified | Claude | dijalankan 2x: 4 user, 10 produk, 9 movement, 3 customer, ledger selisih 0 |
| Fondasi common (apperror, response, validator, query, logger) | Tested | Claude | unit test |
| Middleware (request id, access log, recovery, body limit, auth shell, permission) | Tested | Claude | `app/middleware/auth_test.go`; smoke test curl |
| TxManager | Verified | Claude | `TestTxManagerRollsBackAndJoins` (Postgres asli) |
| Category (fitur referensi) | Verified | Claude | unit + integration repository + integration HTTP |
| Health/readiness + graceful shutdown | Verified | Claude | curl `/healthz`, `/readyz`; log shutdown berurutan |
| T1 Auth (register, login, logout, me, verifier, sesi Redis) | In progress: komponen 1–3 dan 5 Tested (entity, hasher, JWT, session store Redis); komponen 4 dan 6 menunggu implementasi user (test merah sudah divalidasi dengan implementasi pembanding di luar repo); 7–8 belum | **User** | `docs/tasks/T1-auth.md`, `T1-walkthrough.md`; test komponen 1–2 dan script Lua komponen 5 sudah divalidasi Claude di luar repo |
| Helper test Redis (DB 15, hanya hapus `auth:*`) | Implemented | Claude | `internal/testutil/redis.go`; dipakai mulai komponen 5 |
| T2 Product | Planned | **User** | `docs/tasks/T2-product.md` |
| T3 Customer | Planned | **User** | `docs/tasks/T3-customer.md` |
| T4 Inventory | Planned | **User** | `docs/tasks/T4-inventory.md` |
| T5 Sales Order (transaksi) | Planned | **User** | `docs/tasks/T5-sales-order.md` |
| T6 Profile, User & Role management | Planned | User + Claude | `docs/tasks/T6-users-rbac.md` |
| Bruno + Postman collection | Planned | Claude | setelah T1 (butuh login) |
| OpenAPI | Planned | Claude | |
| CI GitHub Actions | Implemented, belum pernah dijalankan (belum ada remote) | Claude | `.github/workflows/ci.yml` |
| Rate limit login | Deferred (opsional di T1) | | |
| Suppliers / purchase order | Deferred | | di luar cakupan inti |

## Traceability 27 requirement (`tugas final project.pdf`)

| # | Requirement | Status | Bukti |
|---|---|---|---|
| 1 | Boilerplate golang | Implemented | layout turunan `micro_users@1c6e259` |
| 2 | `common` untuk config, handler, helper | Implemented | `common/config`, `common/handler/api`, `common/{apperror,validator,query,logger,reqctx}` |
| 3 | Init config di package main | Implemented | `main.go` → `run` → `config.Load` |
| 4 | Folder route untuk grouping | Implemented | `app/route/` |
| 5 | Grouping path, versi API, DI | Implemented | `app/route/master.go` |
| 6 | Transaksi, min. 3 tabel berelasi | Planned (skema Verified) | migration 00004; T5 |
| 7 | Login, JWT, simpan di cache by id | Planned | T1 |
| 8 | Middleware session JWT + Redis | Partial: shell + test, verifier T1 | `app/middleware/auth.go` |
| 9 | Registrasi tanpa middleware | Planned | T1 |
| 10 | CRUD master lewat middleware + role | Implemented untuk category (permission RBAC) | `app/route/master.go` |
| 11 | Response JSON konsisten | Tested | `TestCategoryAPIRejectsBadInput` mengecek envelope di semua kasus error |
| 12 | Validasi bisnis (custom/bind) | Tested | `common/validator` + tag `notblank`; aturan usecase |
| 13 | Logging trace error & success | Implemented | access log + log usecase `op=` + log SQL dengan request_id |
| 14 | Clean architecture | Implemented | `docs/ARCHITECTURE.md` |
| 15 | DI di setiap layer | Implemented | constructor `New...` di route |
| 16 | Layer handler, usecase, repository | Implemented | `app/features/category/*`, `internal/repository/postgres` |
| 17 | Response nested (Preload/mapping) | Planned | T5 detail order |
| 18 | DTO response; model tidak di usecase; mapping di repository | Implemented | `toCategoryEntity`; usecase hanya memakai entity |
| 19 | Golang | Implemented | `go.mod` |
| 20 | Gin | Implemented | |
| 21 | PostgreSQL | Verified | |
| 22 | Redis | Partial: koneksi + readyz Verified; sesi T1 | |
| 23 | Migration + seed | Verified | |
| 24 | Tidak full AI | In progress | `docs/CONTRIBUTION-LOG.md` |
| 25 | Bisa menjelaskan | Planned | mock review setelah T5 |
| 26 | Konsultasi mentor | Planned | pertanyaan di bawah |
| 27 | ZIP ke LMS | Planned | `make zip` |

## Pertanyaan untuk mentor

1. Apakah boleh menyimpan JWT lengkap di Redis (sesuai bunyi tugas), atau lebih disukai hash token saja?
2. Apakah perbaikan boilerplate (format `meta.error` objek, `(T, error)` sebagai pengganti `MetaUsecaseResponse`) bisa diterima?
3. Query parameter invalid dijawab 400 (bukan fallback seperti di materi). Apakah sudah sesuai harapan?
