# Keamanan

Status: bagian yang ditandai **(T1)** atau **(T6)** baru berupa desain. Implementasinya ada di task `docs/tasks/T1-auth.md` dan `T6-users-rbac.md`.

## Sesi: JWT + Redis (D2, D3)

Tugas no. 7 meminta "simpan jwt di cache by id", jadi JWT lengkap disimpan di Redis.

| Item | Desain |
|---|---|
| JWT | HS256, claims `sub` (user id), `jti` (UUIDv7), `iss`, `aud`, `iat`, `nbf`, `exp` (default 15 menit). Role dan permission **tidak** dimasukkan ke JWT |
| Secret | `jwt.secret` base64, minimal 32 byte. Tidak ada fallback (`common/config/config.go` → `SecretBytes`) |
| Key Redis | `auth:session:{user_id}`, berisi `{jti, token, security_version, roles, permissions, issued_at, expires_at}`. Integration test memakai Redis DB 15 (`APP_TEST_REDIS_DB`) |
| Kebocoran lewat serialisasi | Password hash dan token memakai tipe `entity.Secret`: JSON, `fmt`, dan slog mencetak `[REDACTED]`. `entity.Session` dan `entity.AuthUser` menolak di-marshal ke JSON |
| TTL | `exp - now`, sehingga key hilang bersamaan dengan kedaluwarsa JWT |
| Mode | satu sesi aktif per user. Login baru menimpa key, sehingga token lama ditolak karena `jti` berbeda |

### Verifikasi per request (T1, `SessionVerifier.Verify`)

1. Header harus `Bearer <token>`. Selain itu → 401. Sudah diimplementasikan di `app/middleware/auth.go` → `bearerToken`, termasuk test regresi B2.
2. Parse JWT dengan `jwt.WithValidMethods(["HS256"])`, issuer, audience, dan `exp` wajib. Gagal → 401 (`TOKEN_EXPIRED` atau `UNAUTHORIZED`).
3. `GET auth:session:{sub}`. Kalau key tidak ada → 401 `SESSION_REVOKED`. **Error Redis lain → 503. Tidak pernah di-bypass.**
4. Bandingkan `jti` dan token secara constant-time (`crypto/subtle`). Kalau beda → 401 `SESSION_REVOKED`.
5. `SELECT is_active, security_version FROM users WHERE id = ?`. Error DB → 503. User tidak ada, nonaktif, atau versi berbeda → 401 `SESSION_REVOKED`.
6. Principal = user id, jti, roles, dan permissions dari sesi.

Kenapa langkah 5 ada, padahal biayanya satu query PK per request: D9 mensyaratkan izin yang basi tidak boleh tetap berlaku setelah perubahan admin. Menghapus key Redis setelah commit DB bisa gagal (Redis putus sesaat) atau kalah balapan dengan login yang sedang berjalan. Dengan membandingkan `security_version` di DB, keputusan otorisasi selalu mengikuti data yang sudah commit, terlepas dari berhasil atau tidaknya penghapusan key.

### Kapan `security_version` naik (dalam transaksi yang sama dengan perubahannya)

| Kejadian | Query di transaksi | Setelah commit |
|---|---|---|
| role user diubah (T6) | `UPDATE users SET security_version = security_version + 1 WHERE id = ?` | `DEL auth:session:{id}` (best effort, kegagalan di-log) |
| permission sebuah role diubah (T6) | `... WHERE id IN (SELECT user_id FROM user_roles WHERE role_id = ?)` | DEL sesi semua user terdampak |
| akun dinonaktifkan (T6) | `is_active = false`, versi +1 | DEL sesi |
| ganti password (T6) | hash baru, versi +1 | DEL sesi; user harus login ulang |

### Operasi atomik di Redis (T1, `internal/repository/redisstore/session.go`)

| Operasi | Script Lua | Aturan |
|---|---|---|
| `SaveIfNotOlder` | GET → bandingkan `security_version` → SET PX | Sesi yang ada **tidak** ditimpa jika versinya lebih baru dari sesi yang mau disimpan. Versi yang sama → ditimpa (login baru menggantikan sesi lama) |
| `DeleteIfJTI` | GET → bandingkan `jti` → DEL | Hanya menghapus sesi milik token itu sendiri |

### Skenario race dan perilaku yang diharapkan

| # | Skenario | Perilaku | Penjaga |
|---|---|---|---|
| R1 | Login kedua dengan versi sama | Sesi kedua menggantikan yang pertama; token pertama 401 `SESSION_REVOKED` | jti berbeda (verify langkah 4) |
| R2 | Token lama logout setelah login baru | Token lama sudah 401 di middleware. Kalaupun lolos karena race, `DeleteIfJTI` tidak menghapus sesi baru | `DeleteIfJTI` |
| R3 | Dua login bersamaan, versi sama | Tepat satu sesi tersimpan (yang menulis terakhir). Token lainnya 401. Keduanya sah dan tidak ada sesi yang tidak berhak | SET atomik + jti |
| R4 | Admin menaikkan versi **saat** login berjalan (login sudah membaca versi lama `v`) | Login menyimpan sesi `v`, membaca ulang versi = `v+1`, menghapus sesinya sendiri (`DeleteIfJTI`), lalu 409 `LOGIN_RETRY`. Kalau penghapusan gagal, verify langkah 5 tetap menolak | re-check versi + verify langkah 5 |
| R5 | Login basi (`v`) selesai setelah login baru (`v+1`) sudah menyimpan sesi | `SaveIfNotOlder` menolak menimpa, login basi 409 `LOGIN_RETRY`, sesi `v+1` tetap utuh | `SaveIfNotOlder` |
| R6 | DEL sesi setelah perubahan admin gagal (Redis putus sesaat) | Sesi lama masih ada di Redis tetapi ditolak karena versinya berbeda dengan DB | verify langkah 5 |
| R7 | Akun dinonaktifkan | Request berikutnya 401 walaupun sesi masih ada | verify langkah 5 (`is_active`) |
| R8 | Pembersihan sesi basi oleh verify | Verify hanya boleh membersihkan dengan `DeleteIfJTI(jti token itu)`, sehingga tidak pernah menghapus sesi yang lebih baru | `DeleteIfJTI` |

Trade-off yang tersisa:
- Pada R4/R5, user mendapat 409 dan harus login ulang. Ini jarang terjadi dan aman.
- Antara commit perubahan admin dan request berikutnya tidak ada jeda: pengecekan selalu ke DB. Tetapi request yang **sudah lewat middleware** sebelum commit tetap selesai dengan izin lama. Ini batas wajar untuk otorisasi per-request.

### Logout

Compare-and-delete dengan Lua: key hanya dihapus jika `jti` di sesi sama dengan `jti` token yang logout. Token lama tidak bisa mencabut sesi yang lebih baru.

### Konsekuensi menyimpan JWT lengkap di Redis

- Siapa pun yang bisa membaca Redis bisa memakai token yang masih aktif (maksimal 15 menit). Mitigasinya:
  - Redis wajib memakai password (`requirepass`).
  - Port hanya di-bind ke `127.0.0.1`.
  - Tidak ada perintah atau log aplikasi yang mencetak nilai sesi.
  - TTL pendek.
- Alternatif yang lebih aman adalah menyimpan hash SHA-256 token saja (tidak dipakai, karena bunyi tugas meminta JWT disimpan).
- `jti` dan `security_version` sudah cukup untuk verifikasi. Token disimpan untuk memenuhi tugas dan dibandingkan sebagai lapisan tambahan.

## Password (T1)

- bcrypt dengan cost dari config (10–14, default 12).
- Panjang password 8–72 **byte** (aturan di usecase). Catatan: `bcrypt.CompareHashAndPassword` diam-diam **memotong** input di 72 byte, sehingga `PasswordHasher.Compare` menolak input lebih dari 72 byte secara eksplisit (tetap dengan perbandingan dummy supaya waktu respons tidak membedakan akun yang ada). Test regresi: `TestCompareRejectsInputLongerThanBcryptLimit`.
- Hash tidak pernah ada di DTO, response, atau log. Log SQL memakai placeholder (`common/config/infra.go` → `ParamsFilter`).
- Login gagal (email tidak ada atau password salah) → 401 dengan pesan yang sama. Untuk email yang tidak ada tetap dijalankan bcrypt dummy, supaya waktu responsnya setara.

## Perbaikan terhadap boilerplate `micro_users@1c6e259`

| # | Masalah | Status | Bukti |
|---|---|---|---|
| B1 | middleware hanya cek key Redis ada | Didesain (T1) | langkah 4–5 di atas |
| B2 | `GetToken` panic untuk header pendek | **Diperbaiki + test** | `app/middleware/auth_test.go` → `TestMalformedAuthorizationHeaders` |
| B3 | secret hardcoded, algoritma tidak dibatasi | Config **selesai** (`TestInvalidValues`); `WithValidMethods` (T1) | |
| B4 | SQL injection di search/order | **Diperbaiki + test** untuk category | `TestCategorySearchSQLInjectionIsInert`, `TestInvalidValuesAreRejectedNotDefaulted` |
| B5 | registrasi publik bisa memilih role | Didesain (T1): role diambil dari `roles.is_default`; field `role` ditolak oleh `DisallowUnknownFields` | `validator_test.go` → "unknown field (mass assignment)" |
| B6 | user enumeration di login | Didesain (T1) | |
| B7 | semua error → 401 | **Diperbaiki**: `apperror.Kind` → status | `TestRepositoryErrorsAreTranslated` |
| B8 | `err.Error()` dikirim ke client | **Diperbaiki**: hanya `Code` + `Message` aman; cause hanya masuk log 5xx | `TestInternalErrorKeepsCauseForLogsOnly` |
| B9 | tidak ada unique constraint | **Diperbaiki** di migration | |
| B10 | TTL sesi ≠ exp JWT | Didesain (T1) | |
| B11 | Redis tidak ditutup | **Diperbaiki** (`main.go` → `serve`) | log "redis connection closed" |
| B12 | kredensial ter-commit | **Diperbaiki**: hanya template yang di-commit | `.gitignore`, step CI "no secrets committed" |
| B13 | tanpa context, usecase memakai GORM | **Diperbaiki** | lihat `docs/ARCHITECTURE.md` |

## Lain-lain yang sudah aktif

- Field JSON yang tidak dikenal ditolak (mencegah mass assignment).
- Body dibatasi 1 MiB (`http.max_body_bytes`).
- `X-Request-ID` dari client hanya diterima jika cocok dengan `^[A-Za-z0-9._-]{1,64}$` (mencegah log injection).
- Access log tidak mencatat header maupun body.
- Panic → 500 dengan envelope standar; stack trace tidak dikirim ke client.
- Postgres dan Redis hanya bisa diakses dari `127.0.0.1`.
- **Belum ada rate limit login** (opsional di T1, sengaja ditunda). Brute force hanya diperlambat oleh biaya bcrypt. Rencana jika dibutuhkan: counter Redis per email+IP, 5 kali gagal per 15 menit → 429.

## User dan role management (T6)

- Admin terakhir: setiap perubahan yang bisa mengurangi admin aktif (ganti role, nonaktifkan) berjalan dalam transaksi yang lebih dulu mengunci baris role `admin` (`SELECT … FOR UPDATE`), lalu menghitung admin aktif setelah perubahan; jika 0 → rollback, 422 `LAST_ADMIN`. Kunci ini membuat dua admin yang saling mencopot berjalan bergantian, sehingga hanya satu yang berhasil (`TestLastAdminUnderConcurrency`, 25 putaran).
- Admin tidak bisa menonaktifkan dirinya sendiri (`CANNOT_DEACTIVATE_SELF`), dan permission role `admin` tidak bisa diubah lewat API (`ADMIN_ROLE_LOCKED`).
- Kode role/permission yang tidak dikenal ditolak seluruhnya (`UNKNOWN_CODE`), tidak diabaikan diam-diam.
- Jika `DEL` sesi Redis gagal setelah commit, token lama tetap ditolak karena `security_version` di sesi berbeda dengan di PostgreSQL (`TestRevocationHoldsWhenRedisDeleteFails`, 3 kasus).
