# Database

Skema didefinisikan di `migrations/` (goose, di-embed). Model GORM di `internal/model/postgres/` harus mengikuti migration. AutoMigrate tidak dipakai.

| File | Isi |
|---|---|
| `00001_identity_access.sql` | users, roles, permissions, user_roles, role_permissions |
| `00002_rbac_reference_data.sql` | 17 permission, 4 role, matriks role-permission (dibutuhkan di semua environment) |
| `00003_master_data.sql` | categories, products, customers |
| `00004_sales_inventory.sql` | orders, order_items, order_status_histories, stock_movements |

## ERD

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

  users { bigint id PK; varchar email UK; text password_hash; bool is_active; bigint security_version }
  roles { bigint id PK; varchar code UK; bool is_default }
  permissions { bigint id PK; varchar code UK }
  user_roles { bigint user_id PK,FK; bigint role_id PK,FK; bigint assigned_by FK }
  role_permissions { bigint role_id PK,FK; bigint permission_id PK,FK }
  categories { bigint id PK; varchar name "UK lower(name)" }
  products { bigint id PK; varchar sku UK; bigint category_id FK; bigint price; int stock; bool is_active }
  customers { bigint id PK; varchar name; varchar email "UK partial" ; bool is_active }
  orders { bigint id PK; varchar order_number UK; bigint customer_id FK; bigint created_by FK; varchar status; bigint total_amount }
  order_items { bigint id PK; bigint order_id FK; bigint product_id FK; int quantity; bigint unit_price; bigint subtotal }
  order_status_histories { bigint id PK; bigint order_id FK; varchar from_status; varchar to_status; bigint changed_by FK }
  stock_movements { bigint id PK; bigint product_id FK; bigint order_id FK; varchar type; int quantity_change; int stock_before; int stock_after }
```

## Integritas yang dijaga database

| Aturan | Constraint |
|---|---|
| Email user unik dan lowercase | `users_email_key`, `CHECK (email = lower(btrim(email)))` |
| Pivot RBAC tanpa duplikat | PK komposit `(user_id, role_id)`, `(role_id, permission_id)` |
| Hanya satu role default | partial unique index `roles_single_default_idx` |
| Nama kategori unik tanpa membedakan huruf besar/kecil | unique index `lower(name)` |
| Stok tidak pernah negatif | `products.stock CHECK (stock >= 0)` |
| Uang tanpa float | `BIGINT` rupiah; `order_items.subtotal = quantity * unit_price` di-CHECK |
| Produk tidak dobel dalam satu order | `UNIQUE (order_id, product_id)` |
| Timestamp status konsisten | `orders_status_timestamps_chk` |
| Ledger seimbang per baris | `stock_after = stock_before + quantity_change` |
| Arah pergerakan sesuai tipe | `stock_in`/`sale_cancel` > 0, `stock_out`/`sale` < 0 |
| Pembatalan tidak bisa mengembalikan stok dua kali | unique `(order_id, product_id, type)` untuk baris dengan `order_id` |
| Data yang dirujuk tidak bisa dihapus | FK `ON DELETE RESTRICT` (kategori → produk, produk → item/ledger, customer → order) |

## Stok: satu sumber kebenaran

`products.stock` adalah jumlah stok saat ini. `stock_movements` adalah ledger append-only. Setiap perubahan stok wajib menulis keduanya dalam transaksi yang sama. Tidak ada endpoint yang mengubah `stock` secara langsung (create/update produk tidak menerima field `stock`).

Query rekonsiliasi (hasilnya harus 0 baris):

```sql
SELECT p.id, p.stock, COALESCE(SUM(m.quantity_change), 0) AS ledger
FROM products p LEFT JOIN stock_movements m ON m.product_id = p.id
GROUP BY p.id HAVING p.stock <> COALESCE(SUM(m.quantity_change), 0);
```

## Matriks RBAC (migration 00002)

| Permission | admin | sales | warehouse | viewer |
|---|:-:|:-:|:-:|:-:|
| user.read, user.manage, role.read, role.manage | ✓ | | | |
| category.read | ✓ | ✓ | ✓ | ✓ |
| category.write | ✓ | | ✓ | |
| product.read | ✓ | ✓ | ✓ | ✓ |
| product.write | ✓ | | ✓ | |
| customer.read, customer.write | ✓ | ✓ | | |
| customer.delete | ✓ | | | |
| inventory.read | ✓ | ✓ | ✓ | |
| inventory.adjust | ✓ | | ✓ | |
| order.read | ✓ | ✓ | ✓ | |
| order.create, order.complete | ✓ | ✓ | | |
| order.cancel | ✓ | | | |

`viewer` adalah role default untuk registrasi publik (`roles.is_default`). User bisa punya beberapa role. Permission efektifnya adalah gabungan tanpa duplikat:

```sql
SELECT DISTINCT p.code FROM user_roles ur
JOIN role_permissions rp ON rp.role_id = ur.role_id
JOIN permissions p ON p.id = rp.permission_id
WHERE ur.user_id = $1 ORDER BY p.code;
```

## Perintah

```bash
make migrate-up | migrate-down | migrate-status
go run . migrate reset      # rollback semua; ditolak jika app.env=production
make seed                   # idempotent: jalankan ulang tidak menambah data
```

Integration test memakai database terpisah `<db>_test`, yang dibuat otomatis oleh `deploy/postgres/01-test-db.sh` saat container pertama kali jalan. Helper test menolak database yang namanya tidak berakhiran `_test`.
