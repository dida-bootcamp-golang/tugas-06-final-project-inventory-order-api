//go:build integration

package usecase_test

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"

	"gorm.io/gorm"

	"inventory-order-api/app/features/inventory/usecase"
	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
	repo "inventory-order-api/internal/repository/postgres"
	"inventory-order-api/internal/testutil"
)

const testHash = "$2a$04$abcdefghijklmnopqrstuuJ6Q2uY1oV1N5n1y7m5v2c3t4w5x6y7z" // not a real credential

type fixture struct {
	db      *gorm.DB
	uc      usecase.Usecase
	user    int64
	product int64
}

func setup(t *testing.T, stock int64) fixture {
	t.Helper()
	db := testutil.DB(t)
	ctx := context.Background()
	u, err := repo.NewUserRepository(db).CreateWithDefaultRole(ctx, "Gudang", "gudang@example.test", testHash)
	if err != nil {
		t.Fatal(err)
	}
	c, err := repo.NewCategoryRepository(db).Create(ctx, entity.Category{Name: "Alat Tulis"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := repo.NewProductRepository(db).Create(ctx, entity.ProductWrite{SKU: "ATK-001", Name: "Pulpen", CategoryID: c.ID, Price: 5000})
	if err != nil {
		t.Fatal(err)
	}
	uc := usecase.New(repo.NewInventoryRepository(db), repo.NewTxManager(db), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if stock > 0 {
		if _, err := uc.StockIn(ctx, u.ID, p.ID, stock, "initial"); err != nil {
			t.Fatal(err)
		}
	}
	return fixture{db: db, uc: uc, user: u.ID, product: p.ID}
}

func (f fixture) stock(t *testing.T) int64 {
	t.Helper()
	var s int64
	if err := f.db.Raw(`SELECT stock FROM products WHERE id = ?`, f.product).Scan(&s).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func (f fixture) count(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := f.db.Raw(sql, args...).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// reconciled: products.stock equals the ledger sum for every product (docs/DATABASE.md).
func (f fixture) reconciled(t *testing.T) {
	t.Helper()
	n := f.count(t, `SELECT count(*) FROM (SELECT p.id FROM products p LEFT JOIN stock_movements m ON m.product_id = p.id
		GROUP BY p.id HAVING p.stock <> COALESCE(SUM(m.quantity_change), 0)) x`)
	if n != 0 {
		t.Fatalf("%d products where stock != ledger sum", n)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if got := apperror.From(err).Code; got != code {
		t.Fatalf("err = %v (%s), want %s", err, got, code)
	}
}

func TestStockInOutAndNestedMovement(t *testing.T) {
	f := setup(t, 10)
	ctx := context.Background()

	mv, err := f.uc.StockOut(ctx, f.user, f.product, 3, "rusak")
	if err != nil {
		t.Fatal(err)
	}
	if mv.QuantityChange != -3 || mv.StockBefore != 10 || mv.StockAfter != 7 || mv.Type != entity.MovementStockOut ||
		mv.CreatedBy.ID != f.user || mv.CreatedBy.Name != "Gudang" || mv.Product.SKU != "ATK-001" || mv.Reason != "rusak" {
		t.Fatalf("movement = %+v", mv)
	}
	if f.stock(t) != 7 {
		t.Fatalf("stock = %d", f.stock(t))
	}
	f.reconciled(t)
}

func TestStockOutBeyondStockChangesNothing(t *testing.T) {
	f := setup(t, 5)
	_, err := f.uc.StockOut(context.Background(), f.user, f.product, 6, "hilang")
	wantCode(t, err, "INSUFFICIENT_STOCK")
	if f.stock(t) != 5 || f.count(t, `SELECT count(*) FROM stock_movements`) != 1 {
		t.Fatalf("stock = %d, movements = %d; want 5 and only the initial movement", f.stock(t), f.count(t, `SELECT count(*) FROM stock_movements`))
	}
	_, err = f.uc.StockIn(context.Background(), f.user, 999999, 1, "")
	wantCode(t, err, "PRODUCT_NOT_FOUND")
	f.reconciled(t)
}

func TestAdjustment(t *testing.T) {
	f := setup(t, 10)
	ctx := context.Background()

	mv, err := f.uc.Adjust(ctx, f.user, f.product, 7, "stock opname")
	if err != nil || mv.QuantityChange != -3 || mv.StockBefore != 10 || mv.StockAfter != 7 || mv.Type != entity.MovementAdjustment {
		t.Fatalf("adjust down = %+v, %v", mv, err)
	}
	mv, err = f.uc.Adjust(ctx, f.user, f.product, 12, "temuan")
	if err != nil || mv.QuantityChange != 5 || mv.StockAfter != 12 {
		t.Fatalf("adjust up = %+v, %v", mv, err)
	}
	_, err = f.uc.Adjust(ctx, f.user, f.product, 12, "sama")
	wantCode(t, err, "NO_STOCK_CHANGE")
	if n := f.count(t, `SELECT count(*) FROM stock_movements WHERE type = 'adjustment'`); n != 2 {
		t.Fatalf("adjustment rows = %d, a zero difference must not write a ledger row", n)
	}
	_, err = f.uc.Adjust(ctx, f.user, 999999, 1, "x")
	wantCode(t, err, "PRODUCT_NOT_FOUND")
	f.reconciled(t)
}

func TestStockOverflowIsRejected(t *testing.T) {
	f := setup(t, 2147483000)
	_, err := f.uc.StockIn(context.Background(), f.user, f.product, 1000, "overflow")
	wantCode(t, err, "STOCK_LIMIT_EXCEEDED")
	if f.stock(t) != 2147483000 {
		t.Fatalf("stock changed to %d", f.stock(t))
	}
	f.reconciled(t)
}

// 20 concurrent stock-outs of 1 unit on stock 10: exactly 10 succeed, never negative.
func TestConcurrentStockOutNeverOversells(t *testing.T) {
	f := setup(t, 10)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, insufficient := 0, 0
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.uc.StockOut(context.Background(), f.user, f.product, 1, "concurrent")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case apperror.From(err).Code == "INSUFFICIENT_STOCK":
				insufficient++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok != 10 || insufficient != 10 || f.stock(t) != 0 {
		t.Fatalf("ok=%d insufficient=%d stock=%d, want 10/10/0", ok, insufficient, f.stock(t))
	}
	if n := f.count(t, `SELECT count(*) FROM stock_movements WHERE type = 'stock_out'`); n != 10 {
		t.Fatalf("stock_out rows = %d, want 10", n)
	}
	f.reconciled(t)
}

// Concurrent adjustments and stock-outs: row locking keeps every ledger row consistent.
func TestConcurrentAdjustmentsStayConsistent(t *testing.T) {
	f := setup(t, 100)
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _ = f.uc.Adjust(context.Background(), f.user, f.product, int64(50+i), "opname")
		}()
		go func() {
			defer wg.Done()
			_, _ = f.uc.StockOut(context.Background(), f.user, f.product, 1, "keluar")
		}()
	}
	wg.Wait()
	f.reconciled(t)
	// Every row continues from the previous one: no lost update between a read and a write.
	broken := f.count(t, `SELECT count(*) FROM (
		SELECT stock_before, lag(stock_after) OVER (ORDER BY id) AS prev FROM stock_movements WHERE product_id = ?) x
		WHERE prev IS NOT NULL AND stock_before <> prev`, f.product)
	if broken != 0 {
		t.Fatalf("%d ledger rows do not continue from the previous stock_after", broken)
	}
}
