# Tugas 06 - Final Project: Inventory & Sales Order Management API

[![ci](https://github.com/dida-bootcamp-golang/tugas-06-final-project-inventory-order-api/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/dida-bootcamp-golang/tugas-06-final-project-inventory-order-api/actions/workflows/ci.yml)

Final project Golang Backend Bootcamp (pertemuan 6). REST API untuk mengelola katalog produk, stok gudang, pelanggan, dan pesanan penjualan. Fokus utamanya: stok yang selalu konsisten (ledger + transaksi database yang aman dari race condition) dan sesi login yang bisa dicabut kapan saja (JWT + Redis + RBAC relasional).

Status: **implementasi teknis selesai dan terverifikasi** (lihat [Hasil verifikasi](#hasil-verifikasi)). Status akademik (review mentor, submission) dicatat terpisah di [docs/PROGRESS.md](docs/PROGRESS.md).

## Fitur

| Modul | Isi |
|---|---|
| T1 Auth | register, login (JWT + sesi Redis), logout, `me`; satu sesi aktif per user; fail closed (503) jika Redis/Postgres mati |
| Master data | Category, Product (SKU unik, filter harga/stok/kategori), Customer (email opsional tapi unik) |
| T4 Inventory | stock-in, stock-out, stock opname (adjustment), riwayat pergerakan stok (ledger) |
| T5 Sales Order | buat order dalam satu transaksi, complete, cancel (stok dikembalikan), riwayat status, detail nested |
| T6 User & RBAC | profil, ganti password, kelola user (aktif/nonaktif, role), kelola permission role; admin terakhir dilindungi |
| Operasional | migration (goose), seed idempotent, health/readiness, graceful shutdown, log JSON dengan request id |

40 endpoint, daftar lengkap di [docs/API.md](docs/API.md) dan [api/openapi.json](api/openapi.json).

## Tech

- Go 1.27, Gin, GORM (driver pgx), go-redis v9, Viper, goose, golang-jwt v5, bcrypt, `log/slog`
- PostgreSQL 17, Redis 7 (Docker Compose)
- Test: `go test` dengan race detector ke Postgres + Redis asli; koleksi Bruno dan Postman; GitHub Actions

## Arsitektur

```
HTTP ─► route (grouping /api/<modul>/v1, middleware, DI)
        └► handler (bind + validasi DTO) ─► usecase (aturan bisnis, transaksi) ─► repository (SQL/GORM) ─► PostgreSQL
                                                     └► session store ─► Redis
```

- `internal/entity` berisi tipe domain tanpa import framework. Model GORM hanya dipakai di repository; mapping model → entity ada di repository.
- Interface didefinisikan di sisi pemakai (usecase). Transaksi lewat `TxManager.WithinTx`; repository otomatis ikut transaksi dari `context`.
- Detail: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

```
main.go                 config → logger → DB/Redis → router → http.Server (graceful shutdown)
app/route/              composition root: grouping path, versi, middleware, wiring DI
app/middleware/         request id, access log, recovery, body limit, auth, permission
app/features/<modul>/   handler/, usecase/, dto/
internal/entity/        tipe domain
internal/model/postgres model GORM
internal/repository/    postgres/ (repository + TxManager), redisstore/ (sesi)
internal/security/      bcrypt, JWT
common/                 config, apperror, response, validator, query parser, logger
migrations/  seeders/   skema SQL berversi, data development
api/                    openapi.json, bruno/, postman/
scripts/                e2e auth, uji gangguan infra, runner koleksi, generator koleksi
docs/                   dokumentasi lengkap
```

## Database

12 tabel (4 migration). Stok produk hanya berubah lewat ledger `stock_movements`.

```mermaid
erDiagram
  users ||--o{ user_roles : has
  roles ||--o{ user_roles : assigned
  roles ||--o{ role_permissions : grants
  permissions ||--o{ role_permissions : granted
  categories ||--o{ products : groups
  customers ||--o{ orders : places
  users ||--o{ orders : created_by
  orders ||--|{ order_items : contains
  products ||--o{ order_items : "sold as"
  orders ||--o{ order_status_histories : history
  products ||--o{ stock_movements : ledger
  orders |o--o{ stock_movements : "sale / sale_cancel"
  users ||--o{ stock_movements : created_by
```

Kolom, constraint, dan matriks RBAC: [docs/DATABASE.md](docs/DATABASE.md).

## Alur penting

**Auth dan sesi.** Login mengembalikan JWT (15 menit) dan menyimpan sesi di Redis `auth:session:{user_id}`. Setiap request terproteksi: parse JWT → ambil sesi Redis → bandingkan `jti` dan token (constant-time) → cek `is_active` dan `security_version` di PostgreSQL → cek permission. Login baru menggantikan sesi lama; logout menghapusnya.

**RBAC relasional.** `users ↔ user_roles ↔ roles ↔ role_permissions ↔ permissions`. Permission efektif user adalah gabungan semua role-nya. Mengubah role user, permission role, status akun, atau password menaikkan `security_version` di transaksi yang sama, sehingga token lama langsung ditolak walaupun penghapusan sesi Redis gagal. Admin aktif terakhir tidak bisa dihapus, juga ketika dua admin saling mencopot bersamaan.

**Inventory ledger.** Stock-in/out memakai `UPDATE products SET stock = stock + ? WHERE id = ? AND stock + ? >= 0`, sehingga stok tidak pernah negatif walau ada request paralel. Setiap perubahan mencatat satu baris `stock_movements` dengan `stock_before`/`stock_after`.

**Sales Order (satu transaksi).** Cek customer aktif → kunci semua produk `FOR UPDATE ORDER BY id` (urutan kunci tetap, mencegah deadlock) → validasi stok dan harga dari DB → simpan order, item, histori → kurangi stok + ledger → baca ulang detail. Gagal di langkah mana pun membatalkan semuanya. `complete`/`cancel` hanya berhasil dari status `confirmed` (`UPDATE ... WHERE status = 'confirmed'`), sehingga pembatalan ganda tidak mengembalikan stok dua kali.

Jaminan ini dibuktikan oleh test, antara lain: 20 stock-out paralel tidak pernah oversell, dua order berebut unit terakhir (tepat satu berhasil), dua order dengan urutan item terbalik (tanpa deadlock), kegagalan di tengah transaksi (rollback total), dan dua cancel bersamaan (stok dikembalikan sekali).

## Menjalankan

Butuh Go (versi di `go.mod`), Docker + Docker Compose, dan `make`.

```bash
cp .env.example .env                                   # isi password lokal
cp environment/config.example.json environment/config.json
# isi password yang sama di config.json, dan jwt.secret dari:
openssl rand -base64 32

make infra-up        # Postgres :55432 dan Redis :56379 (hanya 127.0.0.1)
make migrate-up      # skema + data referensi RBAC
make seed            # data contoh (khusus development, idempotent)
make run             # API di http://localhost:8090
```

Setiap nilai config bisa ditimpa env var `APP_<SECTION>_<KEY>` (misalnya `APP_JWT_SECRET`). Prioritas: env var, `environment/config.json`, default. Cek: `curl localhost:8090/readyz`.

Akun development dari `make seed` (password `DevOnly#2026`, hanya untuk development; seeder menolak jalan jika `app.env=production`): `admin@inventory.test`, `sales@inventory.test`, `warehouse@inventory.test`, `viewer@inventory.test`.

## Perintah

| Perintah | Fungsi |
|---|---|
| `make check` | gofmt + vet + semua test (unit + integration, race detector) ke database `*_test` dan Redis DB 15 |
| `make test` / `make test-integration` | unit saja / unit + integration |
| `make migrate-status` / `migrate-down` | status / rollback migration |
| `scripts/verify-auth.sh` | e2e auth dengan binary asli (port 8091, DB `*_test`, Redis DB 15) |
| `scripts/outage-check.sh` | matikan/nyalakan Redis lalu Postgres, cek API fail closed (503) |
| `scripts/run-collections.sh` | jalankan koleksi Postman (newman) dan Bruno end-to-end; butuh Node.js |
| `python3 scripts/gen-api.py` | buat ulang `api/openapi.json`, `api/postman/`, `api/bruno/` |
| `make zip` | arsip source dari commit terakhir |

Test tidak pernah menyentuh data development (database `*_test`, Redis DB 15).

## Koleksi API

- **Bruno:** buka folder `api/bruno`, pilih environment `local`, isi secret `adminPassword`, jalankan folder berurutan.
- **Postman:** import `api/postman/collection.json` dan `api/postman/local.environment.json`, isi `adminPassword`.
- **OpenAPI:** [api/openapi.json](api/openapi.json) (Swagger Editor atau ekstensi IDE).

Koleksi berjalan sebagai satu alur end-to-end (54 request) dan menyimpan token serta id secara otomatis. Password tidak disimpan di file koleksi.

## Hasil verifikasi

Dijalankan pada kode akhir; detail perintah dan output di [docs/TESTING.md](docs/TESTING.md).

| Cek | Hasil |
|---|---|
| GitHub Actions (Linux, service container Postgres 17 + Redis 7) | lulus: 152 PASS, 0 FAIL, 0 SKIP |
| `make check` lokal | exit 0, 17 paket |
| Integration test dengan race detector | 152 PASS, 0 FAIL, 0 data race |
| `scripts/verify-auth.sh` / `scripts/outage-check.sh` | 23/23, 15/15 |
| Koleksi Postman / Bruno | 54/54 assertion, 54/54 test |
| OpenAPI vs route Gin | 40 = 40 |
| Migration up → down → up, seed 2× | berhasil, jumlah baris identik |
| Graceful shutdown | request yang sedang berjalan diselesaikan sebelum Redis/Postgres ditutup (test otomatis) |

## Keterbatasan

- Belum ada rate limit login (opsional di spesifikasi). Brute force hanya diperlambat oleh biaya bcrypt.
- Keunikan email customer case-insensitive di level aplikasi (dinormalisasi ke huruf kecil), bukan di unique index database.
- Satu sesi aktif per user (login di perangkat lain mengakhiri sesi sebelumnya), sesuai desain.

## Kontribusi dan penggunaan AI

Project ini dikerjakan dengan bantuan besar AI (Claude). Pembagian jujurnya dicatat di [docs/CONTRIBUTION-LOG.md](docs/CONTRIBUTION-LOG.md): bagian yang ditulis sendiri oleh pemilik repo adalah method `Login` dan `Verify` (dipandu), sedangkan sebagian besar kode lain, termasuk modul T2–T6, ditulis AI dan masih dalam proses review oleh pemilik repo ([docs/OWNER-REVIEW.md](docs/OWNER-REVIEW.md)).

## Dokumentasi

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): layer, alur request, alur transaksi order, startup/shutdown
- [docs/DATABASE.md](docs/DATABASE.md): ERD, constraint, ledger stok, matriks RBAC
- [docs/API.md](docs/API.md): envelope response, kode error, query parameter, daftar endpoint
- [docs/SECURITY.md](docs/SECURITY.md): sesi JWT + Redis, skenario race, RBAC
- [docs/TESTING.md](docs/TESTING.md): cara dan hasil test
- [docs/PROGRESS.md](docs/PROGRESS.md): status fitur dan traceability 27 requirement
- [docs/MENTOR-GUIDE.md](docs/MENTOR-GUIDE.md): skenario demo, SQL, pertanyaan review
- [docs/OWNER-REVIEW.md](docs/OWNER-REVIEW.md): checklist belajar dan tugas lanjutan
- [docs/tasks/](docs/tasks/): spesifikasi T1–T6

## Rilis

Arsip source untuk submission (`final-project-inventory-order-api.zip` + checksum SHA-256) tersedia di [Releases](https://github.com/dida-bootcamp-golang/tugas-06-final-project-inventory-order-api/releases).

## Troubleshooting

| Gejala | Penyebab / solusi |
|---|---|
| `config: jwt.secret is required` | `environment/config.json` belum dibuat atau `jwt.secret` kosong |
| `/readyz` 503 | container belum sehat: `docker compose ps`, lalu `make infra-up` |
| semua route terproteksi 503 | Redis atau Postgres mati (fail closed, disengaja) |
| 401 `SESSION_REVOKED` | login di tempat lain, logout, ganti password, atau role/permission diubah: login ulang |
| `make test-integration` gagal konek | infra belum jalan, atau `.env` tidak cocok dengan container |
| port 55432/56379 terpakai | ubah `POSTGRES_PORT`/`REDIS_PORT` di `.env` dan DSN di `config.json` |
