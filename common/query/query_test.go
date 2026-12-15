package query

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"inventory-order-api/common/apperror"
)

var spec = SortSpec{
	Allowed:      map[string]string{"name": "name", "created_at": "created_at"},
	DefaultField: "created_at",
	DefaultDesc:  true,
}

func parse(t *testing.T, raw string) (*Parser, Page, Sort, string) {
	t.Helper()
	v, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	p := NewParser(v)
	return p, p.Page(), p.Sort(spec), p.Search()
}

func fieldsOf(err error) []string {
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		return nil
	}
	var out []string
	for _, d := range appErr.Details {
		out = append(out, d.Field)
	}
	return out
}

func TestDefaultsWhenMissingOrEmpty(t *testing.T) {
	for _, raw := range []string{"", "page=&limit=&sort_by=&sort_order=&search=", "search=%20%20"} {
		p, page, sort, search := parse(t, raw)
		if err := p.Err(); err != nil {
			t.Fatalf("%q: unexpected error %v", raw, err)
		}
		if page != (Page{Page: 1, Limit: 10}) || sort != (Sort{Column: "created_at", Desc: true}) || search != "" {
			t.Errorf("%q: got page=%+v sort=%+v search=%q", raw, page, sort, search)
		}
	}
}

func TestValidValues(t *testing.T) {
	p, page, sort, search := parse(t, "page=3&limit=100&sort_by=name&sort_order=ASC&search=%20pulpen%20")
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	if page.Offset() != 200 || page.Limit != 100 {
		t.Errorf("page = %+v offset=%d", page, page.Offset())
	}
	if sort != (Sort{Column: "name", Desc: false}) {
		t.Errorf("sort = %+v", sort)
	}
	if search != "pulpen" {
		t.Errorf("search = %q", search)
	}
}

func TestInvalidValuesAreRejectedNotDefaulted(t *testing.T) {
	cases := map[string]string{
		"page=0":                              "page",
		"page=abc":                            "page",
		"limit=101":                           "limit",
		"limit=-1":                            "limit",
		"sort_by=password_hash":               "sort_by",
		"sort_by=name%3BDROP%20TABLE%20users": "sort_by",
		"sort_order=sideways":                 "sort_order",
		"page=1&page=2":                       "page",
		"search=" + string(make101()):         "search",
	}
	for raw, field := range cases {
		p, _, _, _ := parse(t, raw)
		got := fieldsOf(p.Err())
		if len(got) != 1 || got[0] != field {
			t.Errorf("%q: error fields = %v, want [%s]", raw, got, field)
		}
	}
}

func TestAllErrorsReportedTogether(t *testing.T) {
	p, _, _, _ := parse(t, "page=0&limit=1000&sort_by=x&sort_order=y")
	if got := fieldsOf(p.Err()); len(got) != 4 {
		t.Fatalf("fields = %v, want 4", got)
	}
}

func TestOptionalFilters(t *testing.T) {
	v, _ := url.ParseQuery("category_id=5&is_active=false&min_price=0&status=confirmed&date_from=2026-12-01")
	p := NewParser(v)
	id := p.OptionalID("category_id")
	active := p.OptionalBool("is_active")
	minPrice := p.OptionalInt64("min_price", 0)
	status := p.OptionalEnum("status", "confirmed", "cancelled")
	from := p.OptionalDate("date_from", time.UTC)
	missing := p.OptionalID("customer_id")
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	if *id != 5 || *active || *minPrice != 0 || *status != "confirmed" || from.Day() != 1 || missing != nil {
		t.Errorf("unexpected values")
	}

	v, _ = url.ParseQuery("category_id=0&is_active=yes&min_price=-1&status=draft&date_from=01-12-2026")
	p = NewParser(v)
	p.OptionalID("category_id")
	p.OptionalBool("is_active")
	p.OptionalInt64("min_price", 0)
	p.OptionalEnum("status", "confirmed", "cancelled")
	p.OptionalDate("date_from", time.UTC)
	if got := fieldsOf(p.Err()); len(got) != 5 {
		t.Errorf("fields = %v, want 5 errors", got)
	}
}

func make101() []byte {
	b := make([]byte, MaxSearchLen+1)
	for i := range b {
		b[i] = 'a'
	}
	return b
}
