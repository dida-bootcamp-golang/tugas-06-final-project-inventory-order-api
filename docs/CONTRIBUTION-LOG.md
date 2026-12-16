# Log Kontribusi

Catatan jujur tentang siapa mengerjakan apa (tugas no. 24–25). Commit di repo memakai identitas Git pemilik project; tabel ini mencatat bagian yang disiapkan dengan bantuan AI (Claude) dan bagian yang ditulis sendiri.

| Tanggal | Bagian | Penulis | Review | Catatan |
|---|---|---|---|---|
| 2026-12-15 | Discovery Stage A (`_planning/STAGE-A-DISCOVERY.md`, di luar repo) | Claude | User menyetujui D1–D13 | |
| 2026-12-16 | Fondasi: config, infra Docker, migration, seeder, common, middleware, route, main | Claude | disetujui user 2026-12-16 | sesuai D11 |
| 2026-12-16 | Fitur referensi Category + test | Claude | disetujui user 2026-12-16 | contoh pola untuk fitur lain |
| 2026-12-16 | Dokumentasi + task spec T1–T6 | Claude | belum | |
| 2026-12-16 | Sinkronisasi dokumen, tabel race R1–R8, T1 walkthrough, helper test Redis | Claude | belum | |
| 2026-12-16 | Perbaikan `api.Success` (marshal gagal → 500, sebelumnya 200 kosong) + test regresi | Claude | | ditemukan saat review komponen 1 |
| 2026-12-16 | T1 komponen 1–3: entity auth + `Secret`, password hasher, JWT token manager + test | Claude (pair-programming) | user | user meminta pair-programming aktif; komponen ini adalah kontrak dan technical service |
| 2026-12-16 | T1 komponen 5 (session store Redis) + test; perbaikan truncation bcrypt di `Compare` | Claude | | bug ditemukan oleh test usecase saat validasi |
| 2026-12-16 | Scaffold + test perilaku komponen 4 dan 6 (kontrak, fake, 8 + 20 test) | Claude | | isi method tetap dikerjakan user |
| 2026-12-16 | T1 komponen 4 (UserRepository) + 3 test regresi + 3 uji mutasi | Claude (contoh kerja) | user | user secara eksplisit meminta komponen ini sebagai worked example |
| 2026-12-16 | Makefile: kredensial test tidak lagi di-echo ke log | Claude | | ditemukan saat menjalankan `make check` |
| 2026-12-16 | T1 komponen 6: Register, Logout, Me (+ test Me saat DB gagal) | Claude (contoh kerja) | user | |
| 2026-12-16 | T1 komponen 6: Login dan Verify | User (dipandu per blok oleh Claude) | Claude | user mengetik isi method berdasarkan potongan kode dan penjelasan Claude; commit `10e9326` |
| 2026-12-16 | T1 komponen 7–8: DTO, handler, route, DI, test HTTP, script e2e/outage; perbaikan `ContextTimeoutEnabled` Redis | Claude | user | |
| 2026-12-16 | T2 Product (entity, repository, usecase, DTO, handler, route, test) | **Claude, otonom** | **belum direview user** | user meminta eksekusi otonom saat sedang bekerja; rencana awal (T2–T5 ditulis user) tidak terlaksana |
| 2026-12-16 | T3 Customer | **Claude, otonom** | **belum** | |
| 2026-12-16 | T4 Inventory (ledger, concurrency) | **Claude, otonom** | **belum** | |
| 2026-12-16 | T5 Sales Order (transaksi create/complete/cancel + test rollback/concurrency) | **Claude, otonom** | **belum** | bagian paling penting untuk dijelaskan ke mentor |
| 2026-12-16 | T6 Profile, User, Role management + test | **Claude, otonom** | **belum** | |
| 2026-12-16 | Rotasi password dev Postgres + Redis | Claude | disetujui user sebelumnya | JWT secret tidak dirotasi |
| 2026-12-16 | OpenAPI, Bruno, Postman (generator `scripts/gen-api.py`), `scripts/run-collections.sh` | **Claude, otonom** | **belum** | |
| 2026-12-16 | Verifikasi penuh, dokumentasi, panduan mentor, checklist review | **Claude, otonom** | **belum** | |
| 2026-12-16 | Publikasi ke https://github.com/dida-bootcamp-golang/tugas-06-final-project-inventory-order-api, CI (build/unit/integration, fail-not-skip), perbaikan timestamp category `Create` yang ditemukan CI, README publik, rilis v1.0.0, update profil organisasi | **Claude, otonom** | **belum** | atas permintaan user; publikasi diizinkan eksplisit |
| 2026-12-16 | Stabilisasi akhir: test graceful shutdown (`serveOn` + `main_shutdown_integration_test.go`), tutup pool DB pada `seed`, koreksi dokumen, checklist belajar + tugas implementasi pemilik | **Claude, otonom** | **belum** | atas permintaan user "Final Stabilization and Project Handover" |

## Ringkasan jujur (per 2026-12-16)

Bagian yang **diketik sendiri oleh user**: method `Login` dan `Verify` di `app/features/auth/usecase/` (dipandu per blok), termasuk keputusan timeout 2 detik pada `discardSession`. Selain itu, user menyetujui desain (D1–D13), mengarahkan prioritas, dan menjalankan test sendiri untuk Login/Verify.

Hampir semua kode lain, termasuk seluruh T2–T6, **ditulis oleh AI**. Requirement no. 24 ("tidak full AI") karena itu **berisiko**. Rekomendasi sebelum submit: user membaca dan memahami kode T5 dan T6 (lihat `docs/OWNER-REVIEW.md`), mengubah atau menulis ulang bagian yang ingin dijadikan karya sendiri, mencatat perubahan itu di tabel ini, dan berkonsultasi dengan mentor tentang porsi bantuan AI. Commit tidak boleh diatribusikan ulang untuk menyamarkan hal ini.

## Catatan review

Hasil review setiap task user dicatat di sini: tanggal, temuan, dan apakah sudah diperbaiki.
