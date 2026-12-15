//go:build integration

package usecase_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"

	"gorm.io/gorm"

	inventory "inventory-order-api/app/features/inventory/usecase"
	"inventory-order-api/app/features/order/usecase"
	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
	repo "inventory-order-api/internal/repository/postgres"
	"inventory-order-api/internal/testutil"
)

const testHash = "$2a$04$abcdefghijklmnopqrstuuJ6Q2uY1oV1N5n1y7m5v2c3t4w5x6y7z" // not a real credential

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

type fixture struct {
	db       *gorm.DB
	uc       usecase.Usecase
	user     int64
	customer int64
	products []int64 // ATK-001 price 5000, ATK-002 price 12000
}

func setup(t *testing.T, stocks ...int64) fixture {
	t.Helper()
	db := testutil.DB(t)
	ctx := context.Background()
	u, err := repo.NewUserRepository(db).CreateWithDefaultRole(ctx, "Sales", "sales@example.test", testHash)
	if err != nil {
		t.Fatal(err)
	}
	cust, err := repo.NewCustomerRepository(db).Create(ctx, entity.CustomerWrite{Name: "Toko Maju"})
	if err != nil {
		t.Fatal(err)
	}
	cat, _ := repo.NewCategoryRepository(db).Create(ctx, entity.Category{Name: "Alat Tulis"})
	inv := inventory.New(repo.NewInventoryRepository(db), repo.NewTxManager(db), discard)
	f := fixture{db: db, user: u.ID, customer: cust.ID}
	prices := []int64{5000, 12000}
	for i, s := range stocks {
		p, err := repo.NewProductRepository(db).Create(ctx, entity.ProductWrite{
			SKU: []string{"ATK-001", "ATK-002"}[i], Name: "Produk", CategoryID: cat.ID, Price: prices[i]})
		if err != nil {
			t.Fatal(err)
		}
		if s > 0 {
			if _, err := inv.StockIn(ctx, u.ID, p.ID, s, "initial"); err != nil {
				t.Fatal(err)
			}
		}
		f.products = append(f.products, p.ID)
	}
	f.uc = usecase.New(repo.NewOrderRepository(db), repo.NewInventoryRepository(db), repo.NewTxManager(db), discard)
	return f
}

func (f fixture) n(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var v int64
	if err := f.db.Raw(sql, args...).Scan(&v).Error; err != nil {
		t.Fatal(err)
	}
	return v
}

func (f fixture) stock(t *testing.T, i int) int64 {
	return f.n(t, `SELECT stock FROM products WHERE id = ?`, f.products[i])
}

// counts of every table an order writes.
func (f fixture) orderRows(t *testing.T) [4]int64 {
	return [4]int64{
		f.n(t, `SELECT count(*) FROM orders`), f.n(t, `SELECT count(*) FROM order_items`),
		f.n(t, `SELECT count(*) FROM order_status_histories`), f.n(t, `SELECT count(*) FROM stock_movements WHERE order_id IS NOT NULL`),
	}
}

func (f fixture) reconciled(t *testing.T) {
	t.Helper()
	if n := f.n(t, `SELECT count(*) FROM (SELECT p.id FROM products p LEFT JOIN stock_movements m ON m.product_id = p.id
		GROUP BY p.id HAVING p.stock <> COALESCE(SUM(m.quantity_change), 0)) x`); n != 0 {
		t.Fatalf("%d products where stock != ledger sum", n)
	}
}

func (f fixture) order(items ...entity.OrderLineInput) entity.NewOrder {
	return entity.NewOrder{CustomerID: f.customer, CreatedBy: f.user, Notes: "  test  ", Items: items}
}

func line(id, qty int64) entity.OrderLineInput {
	return entity.OrderLineInput{ProductID: id, Quantity: qty}
}

func wantCode(t *testing.T, err error, code string) *apperror.Error {
	t.Helper()
	e := apperror.From(err)
	if err == nil || e.Code != code {
		t.Fatalf("err = %v (%s), want %s", err, e.Code, code)
	}
	return e
}

func TestCreateOrderSuccess(t *testing.T) {
	f := setup(t, 10, 5)
	o, err := f.uc.Create(context.Background(), f.order(line(f.products[1], 2), line(f.products[0], 3)))
	if err != nil {
		t.Fatal(err)
	}
	if o.Status != entity.OrderConfirmed || o.TotalAmount != 3*5000+2*12000 || o.Notes != "test" || o.OrderNumber == "" {
		t.Fatalf("order = %+v", o)
	}
	if o.Customer.Name != "Toko Maju" || o.CreatedBy.Name != "Sales" || len(o.Items) != 2 || len(o.StatusHistory) != 1 {
		t.Fatalf("nested = %+v", o)
	}
	it := o.Items[0]
	if it.UnitPrice != 12000 || it.Subtotal != 24000 || it.Product.SKU != "ATK-002" || it.Product.Category.Name != "Alat Tulis" {
		t.Fatalf("item = %+v", it)
	}
	h := o.StatusHistory[0]
	if h.FromStatus != nil || h.ToStatus != entity.OrderConfirmed || h.ChangedBy.ID != f.user {
		t.Fatalf("history = %+v", h)
	}
	if f.stock(t, 0) != 7 || f.stock(t, 1) != 3 {
		t.Fatalf("stock = %d, %d", f.stock(t, 0), f.stock(t, 1))
	}
	if n := f.n(t, `SELECT count(*) FROM stock_movements WHERE order_id = ? AND type = 'sale'`, o.ID); n != 2 {
		t.Fatalf("sale movements = %d", n)
	}
	// Price snapshot: changing the product price later does not change the order.
	f.db.Exec(`UPDATE products SET price = 1 WHERE id = ?`, f.products[0])
	again, _ := f.uc.Get(context.Background(), o.ID)
	if again.TotalAmount != o.TotalAmount || again.Items[1].UnitPrice != 5000 {
		t.Fatalf("snapshot changed: %+v", again)
	}
	f.reconciled(t)
}

// Business rule failure on the 2nd line: the 1st line's stock write is rolled back too.
func TestCreateOrderInsufficientStockRollsBackEverything(t *testing.T) {
	f := setup(t, 10, 1)
	before := f.orderRows(t)
	_, err := f.uc.Create(context.Background(), f.order(line(f.products[0], 3), line(f.products[1], 2)))
	e := wantCode(t, err, "INSUFFICIENT_STOCK")
	if len(e.Details) != 1 || e.Details[0].Field != "items[1].product_id" {
		t.Errorf("details = %+v", e.Details)
	}
	if f.stock(t, 0) != 10 || f.stock(t, 1) != 1 || f.orderRows(t) != before {
		t.Fatalf("stock %d/%d rows %v -> %v: nothing may change", f.stock(t, 0), f.stock(t, 1), before, f.orderRows(t))
	}
	f.reconciled(t)
}

// failingStock is a test-only wrapper around the real repository that fails on the n-th ledger insert.
type failingStock struct {
	usecase.StockRepository
	failOn int32
	calls  atomic.Int32
}

func (s *failingStock) InsertMovement(ctx context.Context, m entity.NewStockMovement) (int64, error) {
	if s.calls.Add(1) == s.failOn {
		return 0, errors.New("simulated ledger failure")
	}
	return s.StockRepository.InsertMovement(ctx, m)
}

// Failure after real writes (order, items, history, 1st stock update + movement): all rolled back.
func TestCreateOrderFailureAfterPartialWritesRollsBack(t *testing.T) {
	f := setup(t, 10, 5)
	stock := &failingStock{StockRepository: repo.NewInventoryRepository(f.db), failOn: 2}
	uc := usecase.New(repo.NewOrderRepository(f.db), stock, repo.NewTxManager(f.db), discard)
	before := f.orderRows(t)

	_, err := uc.Create(context.Background(), f.order(line(f.products[0], 3), line(f.products[1], 2)))
	wantCode(t, err, apperror.CodeInternal)
	if stock.calls.Load() != 2 {
		t.Fatalf("ledger inserts attempted = %d, want 2 (the first one really happened)", stock.calls.Load())
	}
	if f.stock(t, 0) != 10 || f.stock(t, 1) != 5 || f.orderRows(t) != before {
		t.Fatalf("stock %d/%d rows %v -> %v: everything must roll back", f.stock(t, 0), f.stock(t, 1), before, f.orderRows(t))
	}
	f.reconciled(t)
}

func TestCreateOrderValidatesCustomerAndProducts(t *testing.T) {
	f := setup(t, 10, 5)
	ctx := context.Background()
	o := f.order(line(f.products[0], 1))
	o.CustomerID = 999999
	_, err := f.uc.Create(ctx, o)
	wantCode(t, err, "CUSTOMER_NOT_FOUND")

	f.db.Exec(`UPDATE customers SET is_active = false WHERE id = ?`, f.customer)
	_, err = f.uc.Create(ctx, f.order(line(f.products[0], 1)))
	wantCode(t, err, "CUSTOMER_INACTIVE")
	f.db.Exec(`UPDATE customers SET is_active = true WHERE id = ?`, f.customer)

	_, err = f.uc.Create(ctx, f.order(line(f.products[0], 1), line(999999, 1)))
	e := wantCode(t, err, "PRODUCT_NOT_FOUND")
	if e.Details[0].Field != "items[1].product_id" {
		t.Errorf("details = %+v", e.Details)
	}
	f.db.Exec(`UPDATE products SET is_active = false WHERE id = ?`, f.products[1])
	_, err = f.uc.Create(ctx, f.order(line(f.products[1], 1)))
	wantCode(t, err, "PRODUCT_INACTIVE")
	if f.n(t, `SELECT count(*) FROM orders`) != 0 {
		t.Fatal("rejected orders were stored")
	}
}

// 10 concurrent orders for the last unit: exactly one wins.
func TestConcurrentOrdersForLastUnit(t *testing.T) {
	f := setup(t, 1)
	var ok, conflict atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.uc.Create(context.Background(), f.order(line(f.products[0], 1)))
			switch {
			case err == nil:
				ok.Add(1)
			case apperror.From(err).Code == "INSUFFICIENT_STOCK":
				conflict.Add(1)
			default:
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 || conflict.Load() != 9 || f.stock(t, 0) != 0 || f.n(t, `SELECT count(*) FROM orders`) != 1 {
		t.Fatalf("ok=%d conflict=%d stock=%d orders=%d", ok.Load(), conflict.Load(), f.stock(t, 0), f.n(t, `SELECT count(*) FROM orders`))
	}
	f.reconciled(t)
}

// Orders locking the same two products in opposite request order must not deadlock.
func TestConcurrentOrdersOppositeItemOrderNoDeadlock(t *testing.T) {
	f := setup(t, 100, 100)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			items := []entity.OrderLineInput{line(f.products[0], 1), line(f.products[1], 1)}
			if i%2 == 1 {
				items[0], items[1] = items[1], items[0]
			}
			if _, err := f.uc.Create(context.Background(), f.order(items...)); err != nil {
				t.Errorf("order %d: %v", i, err)
			}
		}()
	}
	wg.Wait()
	if f.stock(t, 0) != 80 || f.stock(t, 1) != 80 {
		t.Fatalf("stock = %d/%d", f.stock(t, 0), f.stock(t, 1))
	}
	f.reconciled(t)
}

func TestCancelRestoresStockOnce(t *testing.T) {
	f := setup(t, 10)
	ctx := context.Background()
	o, _ := f.uc.Create(ctx, f.order(line(f.products[0], 4)))

	c, err := f.uc.Cancel(ctx, f.user, o.ID, " pelanggan batal ")
	if err != nil {
		t.Fatal(err)
	}
	if c.Status != entity.OrderCancelled || c.CancelledAt == nil || len(c.StatusHistory) != 2 || c.StatusHistory[1].Reason != "pelanggan batal" {
		t.Fatalf("cancelled = %+v", c)
	}
	if f.stock(t, 0) != 10 {
		t.Fatalf("stock = %d", f.stock(t, 0))
	}
	_, err = f.uc.Cancel(ctx, f.user, o.ID, "lagi")
	wantCode(t, err, "INVALID_ORDER_STATE")
	_, err = f.uc.Complete(ctx, f.user, o.ID)
	wantCode(t, err, "INVALID_ORDER_STATE")
	if f.stock(t, 0) != 10 || f.n(t, `SELECT count(*) FROM stock_movements WHERE type = 'sale_cancel'`) != 1 ||
		f.n(t, `SELECT count(*) FROM order_status_histories WHERE order_id = ?`, o.ID) != 2 {
		t.Fatal("second cancel changed stock, ledger or history")
	}
	_, err = f.uc.Cancel(ctx, f.user, 999999, "x")
	wantCode(t, err, "ORDER_NOT_FOUND")
	f.reconciled(t)
}

func TestCompleteThenCancelIsRejected(t *testing.T) {
	f := setup(t, 10)
	ctx := context.Background()
	o, _ := f.uc.Create(ctx, f.order(line(f.products[0], 4)))
	c, err := f.uc.Complete(ctx, f.user, o.ID)
	if err != nil || c.Status != entity.OrderCompleted || c.CompletedAt == nil {
		t.Fatalf("complete = %+v, %v", c, err)
	}
	_, err = f.uc.Cancel(ctx, f.user, o.ID, "terlambat")
	wantCode(t, err, "INVALID_ORDER_STATE")
	if f.stock(t, 0) != 6 {
		t.Fatalf("stock = %d, a completed order must keep its stock deduction", f.stock(t, 0))
	}
	f.reconciled(t)
}

// Concurrent complete and cancel of the same order: exactly one transition wins.
func TestConcurrentTransitionsOnlyOneWins(t *testing.T) {
	f := setup(t, 100)
	ctx := context.Background()
	for range 5 {
		o, err := f.uc.Create(ctx, f.order(line(f.products[0], 1)))
		if err != nil {
			t.Fatal(err)
		}
		var wins, conflicts atomic.Int32
		var wg sync.WaitGroup
		for i := range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var err error
				if i%2 == 0 {
					_, err = f.uc.Complete(ctx, f.user, o.ID)
				} else {
					_, err = f.uc.Cancel(ctx, f.user, o.ID, "race")
				}
				switch {
				case err == nil:
					wins.Add(1)
				case apperror.From(err).Code == "INVALID_ORDER_STATE":
					conflicts.Add(1)
				default:
					t.Errorf("unexpected: %v", err)
				}
			}()
		}
		wg.Wait()
		if wins.Load() != 1 || conflicts.Load() != 5 {
			t.Fatalf("wins=%d conflicts=%d", wins.Load(), conflicts.Load())
		}
		if h := f.n(t, `SELECT count(*) FROM order_status_histories WHERE order_id = ?`, o.ID); h != 2 {
			t.Fatalf("history rows = %d, want 2", h)
		}
	}
	f.reconciled(t)
}
