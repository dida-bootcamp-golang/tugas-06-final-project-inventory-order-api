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

// fakeRepo records what the usecase sent and returns a canned error.
type fakeRepo struct {
	saved entity.Category
	err   error
}

func (f *fakeRepo) List(context.Context, entity.CategoryFilter) ([]entity.Category, int64, error) {
	return nil, 0, f.err
}
func (f *fakeRepo) GetByID(_ context.Context, id int64) (entity.Category, error) {
	return entity.Category{ID: id}, f.err
}
func (f *fakeRepo) Create(_ context.Context, c entity.Category) (entity.Category, error) {
	f.saved = c
	c.ID = 1
	return c, f.err
}
func (f *fakeRepo) Update(_ context.Context, c entity.Category) (entity.Category, error) {
	f.saved = c
	return c, f.err
}
func (f *fakeRepo) Delete(context.Context, int64) error { return f.err }

func newUC(repo *fakeRepo) Usecase { return New(repo, slog.New(slog.NewTextHandler(io.Discard, nil))) }

func TestCreateNormalizesInput(t *testing.T) {
	repo := &fakeRepo{}
	c, err := newUC(repo).Create(context.Background(), CategoryInput{Name: "  Alat   Tulis ", Description: "  pulpen  "})
	if err != nil {
		t.Fatal(err)
	}
	if repo.saved.Name != "Alat Tulis" || repo.saved.Description != "pulpen" || c.ID != 1 {
		t.Fatalf("saved = %+v", repo.saved)
	}
}

func TestUpdateUsesPathID(t *testing.T) {
	repo := &fakeRepo{}
	if _, err := newUC(repo).Update(context.Background(), 42, CategoryInput{Name: "X"}); err != nil {
		t.Fatal(err)
	}
	if repo.saved.ID != 42 {
		t.Fatalf("id = %d", repo.saved.ID)
	}
}

func TestRepositoryErrorsAreTranslated(t *testing.T) {
	cases := []struct {
		repoErr error
		code    string
		status  int
	}{
		{entity.ErrNotFound, "CATEGORY_NOT_FOUND", 404},
		{entity.ErrDuplicate, "CATEGORY_NAME_TAKEN", 409},
		{entity.ErrReferenced, "CATEGORY_IN_USE", 409},
		{errors.New("connection reset"), apperror.CodeInternal, 500},
	}
	for _, tc := range cases {
		uc := newUC(&fakeRepo{err: tc.repoErr})
		_, createErr := uc.Create(context.Background(), CategoryInput{Name: "x"})
		deleteErr := uc.Delete(context.Background(), 1)
		for _, err := range []error{createErr, deleteErr} {
			appErr := apperror.From(err)
			if appErr.Code != tc.code || apperror.HTTPStatus(appErr.Kind) != tc.status {
				t.Errorf("%v -> %s/%d, want %s/%d", tc.repoErr, appErr.Code, apperror.HTTPStatus(appErr.Kind), tc.code, tc.status)
			}
		}
	}
}

func TestInternalErrorKeepsCauseForLogsOnly(t *testing.T) {
	cause := errors.New("pq: password authentication failed")
	_, err := newUC(&fakeRepo{err: cause}).Get(context.Background(), 1)
	appErr := apperror.From(err)
	if !errors.Is(err, cause) {
		t.Error("cause should be preserved for logging")
	}
	if appErr.Message != "internal server error" {
		t.Errorf("client message leaks internals: %q", appErr.Message)
	}
}
