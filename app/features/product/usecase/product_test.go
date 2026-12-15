package usecase

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"inventory-order-api/common/apperror"
	"inventory-order-api/internal/entity"
)

type fakeRepo struct {
	saved entity.ProductWrite
	err   error
}

func (f *fakeRepo) List(context.Context, entity.ProductFilter) ([]entity.Product, int64, error) {
	return nil, 0, f.err
}
func (f *fakeRepo) GetByID(_ context.Context, id int64) (entity.Product, error) {
	return entity.Product{ID: id}, f.err
}
func (f *fakeRepo) Create(_ context.Context, w entity.ProductWrite) (entity.Product, error) {
	f.saved = w
	return entity.Product{ID: 1}, f.err
}
func (f *fakeRepo) Update(_ context.Context, id int64, w entity.ProductWrite) (entity.Product, error) {
	f.saved = w
	return entity.Product{ID: id}, f.err
}
func (f *fakeRepo) Delete(context.Context, int64) error { return f.err }

func newUC(r *fakeRepo) Usecase { return New(r, slog.New(slog.NewTextHandler(io.Discard, nil))) }

func TestCreateNormalizes(t *testing.T) {
	r := &fakeRepo{}
	if _, err := newUC(r).Create(context.Background(), entity.ProductWrite{SKU: " ATK-1 ", Name: "  Pulpen   Biru ", Description: " x "}); err != nil {
		t.Fatal(err)
	}
	if r.saved.SKU != "ATK-1" || r.saved.Name != "Pulpen Biru" || r.saved.Description != "x" {
		t.Errorf("saved = %+v", r.saved)
	}
}

func TestErrorsAreTranslated(t *testing.T) {
	cases := []struct {
		repoErr error
		code    string
		status  int
	}{
		{entity.ErrNotFound, "PRODUCT_NOT_FOUND", 404},
		{entity.ErrDuplicate, "SKU_TAKEN", 409},
		{entity.ErrInvalidReference, "CATEGORY_NOT_FOUND", 422},
		{entity.ErrReferenced, "PRODUCT_IN_USE", 409},
		{errors.New("connection reset"), apperror.CodeInternal, 500},
	}
	for _, tc := range cases {
		uc := newUC(&fakeRepo{err: tc.repoErr})
		_, cErr := uc.Create(context.Background(), entity.ProductWrite{})
		_, uErr := uc.Update(context.Background(), 1, entity.ProductWrite{})
		dErr := uc.Delete(context.Background(), 1)
		for _, err := range []error{cErr, uErr, dErr} {
			e := apperror.From(err)
			if e.Code != tc.code || apperror.HTTPStatus(e.Kind) != tc.status {
				t.Errorf("%v -> %s/%d, want %s/%d", tc.repoErr, e.Code, apperror.HTTPStatus(e.Kind), tc.code, tc.status)
			}
		}
	}
}
