# Inventory & Sales Order API

Final project Golang Backend Bootcamp. REST API untuk mengelola katalog, stok, pelanggan, dan pesanan penjualan, dengan transaksi database yang menjaga stok tetap konsisten.

Stack: Go, Gin, GORM, PostgreSQL 17, Redis 7, JWT, Goose, `log/slog`.

Status pengerjaan per fitur ada di [docs/PROGRESS.md](docs/PROGRESS.md).

## Menjalankan secara lokal

Butuh Go (versi di `go.mod`), Docker + Docker Compose, dan `make`.

```bash
cp .env.example .env                                   # isi password lokal
cp environment/config.example.json environment/config.json
# isi password yang sama di config.json, dan jwt.secret dari:
openssl rand -base64 32

make infra-up        # Postgres :55432 dan Redis :56379 (container fp-inventory-*)
make migrate-up      # buat skema + data referensi RBAC
make seed            # data contoh (khusus development)
make run             # API di http://localhost:8090
```

Setiap nilai config bisa ditimpa dengan env var `APP_<SECTION>_<KEY>`, misalnya `APP_JWT_SECRET` atau `APP_POSTGRES_DSN`. Urutan prioritasnya: env var, lalu `environment/config.json`, lalu default aplikasi.

Cek: `curl localhost:8090/healthz` dan `curl localhost:8090/readyz`.

### Akun development

Dibuat oleh `make seed`. Hanya untuk development; seeder menolak jalan jika `app.env=production`.

| Email | Role | Password |
|---|---|---|
| admin@inventory.test | admin | `DevOnly#2026` |
| sales@inventory.test | sales | `DevOnly#2026` |
| warehouse@inventory.test | warehouse | `DevOnly#2026` |
| viewer@inventory.test | viewer | `DevOnly#2026` |

## Perintah

| Perintah | Fungsi |
|---|---|
| `make test` | unit test |
| `make test-integration` | unit + integration test ke database `*_test` |
| `make check` | gofmt + vet + semua test (sama dengan CI) |
| `make migrate-status` / `migrate-down` | status / rollback migration |
| `make zip` | arsip submission dari commit terakhir |
| `scripts/verify-auth.sh` | e2e auth dengan binary asli (port 8091, DB `*_test`, Redis DB 15) |
| `scripts/outage-check.sh` | matikan/nyalakan Redis lalu Postgres, cek API fail closed (503) |
| `scripts/run-collections.sh` | jalankan koleksi Postman (newman) dan Bruno end-to-end; butuh Node.js |
| `python3 scripts/gen-api.py` | buat ulang `api/openapi.json`, `api/postman/`, `api/bruno/` |

## Mencoba API

- **Bruno:** buka folder `api/bruno`, pilih environment `local`, isi secret `adminPassword` (`DevOnly#2026`), lalu jalankan foldernya berurutan.
- **Postman:** import `api/postman/collection.json` dan `api/postman/local.environment.json`, isi `adminPassword`.
- **OpenAPI:** `api/openapi.json` (bisa dibuka di Swagger Editor atau ekstensi IDE).

Token dan id hasil request disimpan otomatis untuk request berikutnya.

## Troubleshooting

| Gejala | Penyebab / solusi |
|---|---|
| `config: jwt.secret is required` | `environment/config.json` belum dibuat atau `jwt.secret` kosong; isi dengan `openssl rand -base64 32` |
| `/readyz` 503 | container belum sehat: `docker compose ps`, lalu `make infra-up` |
| semua route terproteksi 503 | Redis atau Postgres mati (fail closed, disengaja) |
| 401 `SESSION_REVOKED` | sudah login di tempat lain, logout, ganti password, atau role/permission diubah: login ulang |
| `make test-integration` gagal konek | infra belum jalan, atau `.env` tidak berisi password yang sama dengan container |
| port 55432/56379 sudah dipakai | ubah `POSTGRES_PORT`/`REDIS_PORT` di `.env` dan DSN di `config.json` |

## Struktur

```
main.go                 config -> logger -> DB/Redis -> router -> http.Server (graceful shutdown)
app/route/              composition root: grouping path, versi, middleware, wiring DI
app/middleware/         request id, access log, recovery, body limit, auth, permission
app/features/<f>/       handler/ (HTTP), usecase/ (aturan bisnis), dto/ (request/response)
internal/entity/        tipe domain, tanpa Gin/GORM/Redis
internal/model/postgres model GORM (hanya dipakai repository)
internal/repository/    implementasi repository + mapping model -> entity, TxManager
common/                 config, apperror, response, validator, query parser, logger
migrations/             SQL berversi (goose, di-embed ke binary)
seeders/                data development
docs/                   arsitektur, database, API, keamanan, progres, task
```

Penjelasan lengkap ada di [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Dokumentasi

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): layer, alur request, dependency
- [docs/DATABASE.md](docs/DATABASE.md): ERD, constraint, ledger stok, matriks RBAC
- [docs/API.md](docs/API.md): kontrak response, kode error, query parameter
- [docs/SECURITY.md](docs/SECURITY.md): sesi JWT + Redis, RBAC, perbaikan dari boilerplate
- [docs/PROGRESS.md](docs/PROGRESS.md): status fitur dan traceability 27 requirement
- [docs/TESTING.md](docs/TESTING.md): cara dan hasil test
- [docs/tasks/](docs/tasks/): spesifikasi task implementasi
- [docs/CONTRIBUTION-LOG.md](docs/CONTRIBUTION-LOG.md): siapa mengerjakan apa (termasuk porsi AI)
- [docs/MENTOR-GUIDE.md](docs/MENTOR-GUIDE.md): skenario demo, SQL, dan pertanyaan mentor
- [docs/OWNER-REVIEW.md](docs/OWNER-REVIEW.md): checklist review kode sebelum submit
