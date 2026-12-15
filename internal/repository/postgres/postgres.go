// Package postgres implements repositories with GORM. GORM models never leave this package
// (and internal/model/postgres): every method maps them to entity types before returning.
package postgres

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"inventory-order-api/common/query"
	"inventory-order-api/internal/entity"
)

type txKey struct{}

// TxManager runs a function in one database transaction. Repositories called with the
// returned context automatically join that transaction, so usecases never see *gorm.DB.
type TxManager struct{ db *gorm.DB }

func NewTxManager(db *gorm.DB) *TxManager { return &TxManager{db: db} }

func (m *TxManager) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return fn(ctx) // already inside a transaction: join it
	}
	return m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}

// conn returns the transaction from ctx if there is one, otherwise the pool.
func conn(ctx context.Context, db *gorm.DB) *gorm.DB {
	if tx, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return tx
	}
	return db.WithContext(ctx)
}

// likePattern escapes LIKE wildcards so a search for "50%" matches literally.
func likePattern(s string) string {
	s = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
	return "%" + s + "%"
}

// orderBy builds ORDER BY from an allowlisted column plus id as a deterministic tie-breaker.
func orderBy(s query.Sort) clause.OrderBy {
	return clause.OrderBy{Columns: []clause.OrderByColumn{
		{Column: clause.Column{Name: s.Column}, Desc: s.Desc},
		{Column: clause.Column{Name: "id"}, Desc: s.Desc},
	}}
}

// mapError converts driver errors (translated by gorm's TranslateError) into entity errors.
// onDelete tells whether a foreign key violation means "still referenced" or "invalid reference".
func mapError(err error, onDelete bool) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, gorm.ErrRecordNotFound):
		return entity.ErrNotFound
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return entity.ErrDuplicate
	case errors.Is(err, gorm.ErrForeignKeyViolated) && onDelete:
		return entity.ErrReferenced
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return entity.ErrInvalidReference
	default:
		return err
	}
}
