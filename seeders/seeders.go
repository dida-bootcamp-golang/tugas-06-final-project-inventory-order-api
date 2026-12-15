// Package seeders inserts deterministic, fictional development data. Every insert is idempotent
// (ON CONFLICT DO NOTHING on natural keys), so running it twice changes nothing.
// It refuses to run in production. Roles and permissions come from migration 00002, not from here.
package seeders

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"inventory-order-api/common/config"
)

// DevPassword is the shared password of every seeded account. Development only.
const DevPassword = "DevOnly#2026"

type devUser struct{ name, email, role string }

var devUsers = []devUser{
	{"Admin Demo", "admin@inventory.test", "admin"},
	{"Sales Demo", "sales@inventory.test", "sales"},
	{"Warehouse Demo", "warehouse@inventory.test", "warehouse"},
	{"Viewer Demo", "viewer@inventory.test", "viewer"},
}

var devCategories = []struct{ name, desc string }{
	{"Alat Tulis", "Pulpen, pensil, spidol"},
	{"Kertas", "Kertas HVS, buku tulis, map"},
	{"Perlengkapan Kantor", "Stapler, gunting, lakban"},
}

var devProducts = []struct {
	sku, name, category string
	price               int64
	stock               int
	active              bool
}{
	{"ATK-PEN-001", "Pulpen Gel Hitam 0.5", "Alat Tulis", 4500, 200, true},
	{"ATK-PEN-002", "Pulpen Gel Biru 0.5", "Alat Tulis", 4500, 150, true},
	{"ATK-PCL-001", "Pensil 2B", "Alat Tulis", 3000, 300, true},
	{"ATK-SPD-001", "Spidol Whiteboard Hitam", "Alat Tulis", 9500, 80, true},
	{"KRT-HVS-A4", "Kertas HVS A4 70gsm (rim)", "Kertas", 52000, 40, true},
	{"KRT-BKT-038", "Buku Tulis 38 Lembar", "Kertas", 4000, 500, true},
	{"KRT-MAP-001", "Map Plastik Kancing", "Kertas", 3500, 0, true},
	{"KNT-STP-010", "Stapler No.10", "Perlengkapan Kantor", 18000, 25, true},
	{"KNT-GNT-001", "Gunting Kertas Sedang", "Perlengkapan Kantor", 12500, 1, true}, // last unit: concurrency demo
	{"KNT-LKB-001", "Lakban Bening 2 inch", "Perlengkapan Kantor", 11000, 60, false},
}

var devCustomers = []struct{ name, email, phone, address string }{
	{"Toko Sinar Jaya (demo)", "sinarjaya@customer.test", "081200000001", "Jl. Contoh No. 1, Bandung"},
	{"CV Maju Bersama (demo)", "majubersama@customer.test", "081200000002", "Jl. Contoh No. 2, Jakarta"},
	{"Koperasi Sekolah Harapan (demo)", "", "081200000003", "Jl. Contoh No. 3, Surabaya"},
}

func Run(ctx context.Context, db *gorm.DB, cfg config.Config) error {
	if cfg.App.Env == config.EnvProduction {
		return errors.New("seeding is disabled when app.env=production")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(DevPassword), cfg.Auth.BcryptCost)
	if err != nil {
		return err
	}

	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, u := range devUsers {
			if err := tx.Exec(`INSERT INTO users (name, email, password_hash) VALUES (?, ?, ?)
				ON CONFLICT (email) DO NOTHING`, u.name, u.email, string(hash)).Error; err != nil {
				return fmt.Errorf("seed user %s: %w", u.email, err)
			}
			if err := tx.Exec(`INSERT INTO user_roles (user_id, role_id)
				SELECT u.id, r.id FROM users u, roles r WHERE u.email = ? AND r.code = ?
				ON CONFLICT DO NOTHING`, u.email, u.role).Error; err != nil {
				return fmt.Errorf("seed role for %s: %w", u.email, err)
			}
		}

		for _, c := range devCategories {
			if err := tx.Exec(`INSERT INTO categories (name, description) VALUES (?, ?)
				ON CONFLICT ((lower(name))) DO NOTHING`, c.name, c.desc).Error; err != nil {
				return fmt.Errorf("seed category %s: %w", c.name, err)
			}
		}

		var warehouseID int64
		if err := tx.Raw(`SELECT id FROM users WHERE email = 'warehouse@inventory.test'`).Scan(&warehouseID).Error; err != nil {
			return err
		}
		for _, p := range devProducts {
			var ids []int64
			err := tx.Raw(`INSERT INTO products (sku, name, category_id, price, is_active)
				SELECT ?, ?, id, ?, ? FROM categories WHERE lower(name) = lower(?)
				ON CONFLICT (sku) DO NOTHING RETURNING id`, p.sku, p.name, p.price, p.active, p.category).
				Scan(&ids).Error
			if err != nil {
				return fmt.Errorf("seed product %s: %w", p.sku, err)
			}
			if len(ids) == 0 || p.stock == 0 {
				continue // already seeded, or nothing to stock
			}
			// Initial stock goes through the ledger like any other stock change.
			if err := tx.Exec(`INSERT INTO stock_movements
				(product_id, type, quantity_change, stock_before, stock_after, reason, created_by)
				VALUES (?, 'stock_in', ?, 0, ?, 'initial stock (dev seed)', ?)`,
				ids[0], p.stock, p.stock, warehouseID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE products SET stock = ? WHERE id = ?`, p.stock, ids[0]).Error; err != nil {
				return err
			}
		}

		for _, c := range devCustomers {
			var email any
			if c.email != "" {
				email = c.email
			}
			if err := tx.Exec(`INSERT INTO customers (name, email, phone, address)
				SELECT ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM customers WHERE name = ?)`,
				c.name, email, c.phone, c.address, c.name).Error; err != nil {
				return fmt.Errorf("seed customer %s: %w", c.name, err)
			}
		}
		return nil
	})
}
