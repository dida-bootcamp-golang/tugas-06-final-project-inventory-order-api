package security

import (
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func newHasher(t *testing.T, cost int) *PasswordHasher {
	t.Helper()
	h, err := NewPasswordHasher(cost)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHashAndCompare(t *testing.T) {
	h := newHasher(t, bcrypt.MinCost) // fast in tests; production cost comes from config (10-14)
	hash, err := h.Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "correct horse" || !strings.HasPrefix(hash, "$2") {
		t.Fatalf("not a bcrypt hash: %q", hash)
	}
	if !h.Compare(hash, "correct horse") {
		t.Error("correct password rejected")
	}
	for _, wrong := range []string{"correct horsf", "Correct horse", "", "correct horse "} {
		if h.Compare(hash, wrong) {
			t.Errorf("wrong password %q accepted", wrong)
		}
	}
	again, _ := h.Hash("correct horse")
	if again == hash {
		t.Error("two hashes of the same password must differ (random salt)")
	}
}

func TestCostIsConfigurableAndValidated(t *testing.T) {
	h := newHasher(t, 5)
	hash, _ := h.Hash("password")
	if cost, err := bcrypt.Cost([]byte(hash)); err != nil || cost != 5 {
		t.Errorf("cost = %d, %v; want 5", cost, err)
	}
	for _, bad := range []int{0, 3, 32} {
		if _, err := NewPasswordHasher(bad); err == nil {
			t.Errorf("cost %d should be rejected (bcrypt would silently change it)", bad)
		}
	}
}

func TestPasswordLengthIsMeasuredInBytes(t *testing.T) {
	h := newHasher(t, bcrypt.MinCost)
	for _, ok := range []string{strings.Repeat("a", 72), strings.Repeat("é", 36)} { // both 72 bytes
		if _, err := h.Hash(ok); err != nil {
			t.Errorf("%d bytes should hash: %v", len(ok), err)
		}
	}
	for _, long := range []string{strings.Repeat("a", 73), strings.Repeat("é", 37)} { // 73 and 74 bytes
		if _, err := h.Hash(long); !errors.Is(err, bcrypt.ErrPasswordTooLong) {
			t.Errorf("%d bytes: err = %v, want ErrPasswordTooLong", len(long), err)
		}
	}
}

// Regression: x/crypto's CompareHashAndPassword truncates to 72 bytes, so without the explicit
// check a 73+ byte password sharing the first 72 bytes would be accepted.
func TestCompareRejectsInputLongerThanBcryptLimit(t *testing.T) {
	h := newHasher(t, bcrypt.MinCost)
	base := strings.Repeat("a", 72)
	hash, err := h.Hash(base)
	if err != nil {
		t.Fatal(err)
	}
	if !h.Compare(hash, base) {
		t.Fatal("exact 72-byte password rejected")
	}
	for _, longer := range []string{base + "a", base + "anything", base + "é"} {
		if h.Compare(hash, longer) {
			t.Errorf("%d-byte password matched a 72-byte hash (truncation)", len(longer))
		}
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(base+"x")) != nil {
		t.Log("note: library no longer truncates; the explicit check is now redundant but harmless")
	}
}

func TestCompareNeverPanicsOnBadHash(t *testing.T) {
	h := newHasher(t, bcrypt.MinCost)
	for _, bad := range []string{"", "not-a-hash", "$2a$10$short", "$2a$99$" + strings.Repeat("a", 53)} {
		if h.Compare(bad, "x") {
			t.Errorf("garbage hash %q accepted", bad)
		}
	}
}

// CompareDummy must actually run bcrypt at the configured cost. The check is deliberately loose
// (dummy >= 1/4 of a real compare) so it does not flake; it catches a no-op implementation.
func TestCompareDummyCostsAboutAsMuchAsARealCompare(t *testing.T) {
	h := newHasher(t, 10)
	hash, _ := h.Hash("password")

	start := time.Now()
	h.Compare(hash, "wrong")
	real := time.Since(start)

	start = time.Now()
	h.CompareDummy("wrong")
	dummy := time.Since(start)

	if dummy < real/4 {
		t.Errorf("dummy compare took %v, real compare %v: dummy is not doing comparable work", dummy, real)
	}
}
