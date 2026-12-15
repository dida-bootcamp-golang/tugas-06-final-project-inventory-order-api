// Package security holds technical services (password hashing, JWT). Usecases depend on them
// through interfaces they define themselves, so the usecase never imports bcrypt or jwt.
package security

import (
	"crypto/rand"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// MaxPasswordBytes is bcrypt's input limit. Password policy (min/max length) is enforced by the
// auth usecase; Hash still refuses longer input instead of silently truncating it.
const MaxPasswordBytes = 72

type PasswordHasher struct {
	cost      int
	dummyHash []byte
}

// NewPasswordHasher validates cost explicitly: bcrypt itself silently replaces a cost below
// MinCost with DefaultCost, which would hide a configuration mistake.
func NewPasswordHasher(cost int) (*PasswordHasher, error) {
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		return nil, fmt.Errorf("bcrypt cost %d out of range [%d, %d]", cost, bcrypt.MinCost, bcrypt.MaxCost)
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	dummy, err := bcrypt.GenerateFromPassword(random, cost) // unguessable, never matches a real password
	if err != nil {
		return nil, err
	}
	return &PasswordHasher{cost: cost, dummyHash: dummy}, nil
}

// Hash returns a salted bcrypt hash. Input over 72 bytes returns bcrypt.ErrPasswordTooLong.
func (h *PasswordHasher) Hash(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), h.cost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Compare reports whether password matches hash. A malformed hash is simply a mismatch.
// bcrypt.CompareHashAndPassword silently truncates input to 72 bytes, so "72 bytes + anything"
// would match; longer input is rejected here. The dummy compare keeps the timing of that path
// similar to a real compare, so it does not reveal that the account exists.
func (h *PasswordHasher) Compare(hash, password string) bool {
	if len(password) > MaxPasswordBytes {
		h.CompareDummy(password[:MaxPasswordBytes])
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// CompareDummy spends about the same CPU time as Compare against a real hash of the same cost.
// Login calls it for unknown emails to reduce (not eliminate) the timing difference between
// "no such account" and "wrong password".
func (h *PasswordHasher) CompareDummy(password string) {
	_ = bcrypt.CompareHashAndPassword(h.dummyHash, []byte(password))
}
