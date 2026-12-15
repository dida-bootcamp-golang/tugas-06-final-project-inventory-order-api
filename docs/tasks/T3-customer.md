# T3: Customer

Requirement: 10, 11, 12.

## Endpoint (`/api/master/v1/customers`)

| Operasi | Permission |
|---|---|
| GET list, GET `/:id` | customer.read |
| POST, PUT `/:id` | customer.write |
| DELETE `/:id` | customer.delete (hanya admin) |

## Request

`{name, email?, phone?, address?, is_active}`

- `email` opsional. String kosong disimpan sebagai NULL (unique index parsial). Normalisasi ke lowercase.
- `phone`: angka dengan awalan `+` opsional, 8–20 karakter. Pertimbangkan validator kustom.

## Query list

- `search`: nama, email, phone
- `is_active`
- `sort_by`: `name`, `created_at`

## Aturan bisnis

- Email duplikat → 409 `CUSTOMER_EMAIL_TAKEN`.
- Delete customer yang punya order → 409 `CUSTOMER_HAS_ORDERS`.
- Customer nonaktif tidak bisa dipakai untuk order baru. Aturan ini dicek di T5.

## Acceptance criteria

- [ ] Dua customer tanpa email bisa dibuat (NULL tidak bentrok).
- [ ] Viewer mendapat 403 pada list customer; sales boleh membuat; hanya admin boleh menghapus.
- [ ] Test repository + HTTP.
