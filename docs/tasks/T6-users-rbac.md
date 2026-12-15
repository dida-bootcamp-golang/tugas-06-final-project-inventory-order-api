# T6: Profil, User & Role management

Requirement tambahan dari D9. Bergantung pada T1. Pembagian: user mengerjakan profil dan ganti password; bagian admin dikerjakan bersama (Claude bisa memberi contoh usecase revokasi).

## Endpoint

| Method | Path | Permission | Catatan |
|---|---|---|---|
| GET | `/api/users/v1/profile` | login | sama dengan `/auth/v1/me` |
| PUT | `/api/users/v1/profile` | login | `{name, email}`; email bentrok → 409 |
| PUT | `/api/users/v1/profile/password` | login | `{current_password, new_password}`; versi +1, sesi dihapus → 200, harus login ulang |
| GET | `/api/users/v1/users` | user.read | search name/email, filter `role`, `is_active`, pagination |
| GET | `/api/users/v1/users/:id` | user.read | dengan roles |
| PATCH | `/api/users/v1/users/:id/status` | user.manage | `{is_active}`; nonaktif → versi +1, sesi dihapus |
| PUT | `/api/users/v1/users/:id/roles` | user.manage | `{role_codes: [...]}`, ganti seluruh set role, minimal 1 |
| GET | `/api/users/v1/roles` | role.read | role + permissions |
| PUT | `/api/users/v1/roles/:id/permissions` | role.manage | `{permission_codes: [...]}`; versi +1 untuk semua user pemegang role |

## Aturan bisnis

- Admin tidak bisa menonaktifkan dirinya sendiri atau melepas role admin terakhirnya. Harus selalu ada minimal satu admin aktif → 422 `LAST_ADMIN`.
- Kode role atau permission yang tidak dikenal → 422.
- Kenaikan `security_version` dilakukan di transaksi yang sama dengan perubahan; penghapusan sesi dilakukan setelah commit (kegagalan di-log, keamanan tetap dijamin oleh pengecekan versi).

## Acceptance criteria

- [ ] Sales login → admin melepas role sales → token sales langsung 401 di request berikutnya.
- [ ] Admin mencabut `order.create` dari role sales → **semua** user sales 401 lalu login ulang dengan permission baru.
- [ ] Simulasi kegagalan Redis saat DEL (fake `SessionStore`): token lama tetap ditolak karena versi berbeda.
- [ ] Ganti password → token lama 401; login dengan password lama 401.
