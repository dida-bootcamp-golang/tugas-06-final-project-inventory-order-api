// Package query parses list query parameters (search, filters, sorting, pagination) with explicit rules:
//   - missing or empty parameter  -> documented default (or no filter)
//   - present but invalid value   -> 400 INVALID_QUERY_PARAMETER, never a silent fallback
//   - sort columns                -> only from an allowlist, so user input never reaches SQL as an identifier
package query

import (
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"inventory-order-api/common/apperror"
)

const (
	DefaultPage  = 1
	DefaultLimit = 10
	MaxLimit     = 100
	MaxSearchLen = 100
)

type Page struct {
	Page  int
	Limit int
}

func (p Page) Offset() int { return (p.Page - 1) * p.Limit }

// Sort is safe to hand to the repository: Column comes from the allowlist, never from the request.
type Sort struct {
	Column string
	Desc   bool
}

// SortSpec maps public sort_by values to database columns.
type SortSpec struct {
	Allowed      map[string]string
	DefaultField string
	DefaultDesc  bool
}

// Parser collects every invalid parameter so the client gets all problems in one response.
type Parser struct {
	values url.Values
	errs   []apperror.FieldError
}

func NewParser(v url.Values) *Parser { return &Parser{values: v} }

func (p *Parser) fail(field, msg string) {
	p.errs = append(p.errs, apperror.FieldError{Field: field, Message: msg})
}

// raw returns the trimmed value and whether it is non-empty. Repeated parameters are rejected.
func (p *Parser) raw(name string) (string, bool) {
	vals, ok := p.values[name]
	if !ok {
		return "", false
	}
	if len(vals) > 1 {
		p.fail(name, "must not be repeated")
		return "", false
	}
	v := strings.TrimSpace(vals[0])
	return v, v != ""
}

func (p *Parser) Page() Page {
	return Page{
		Page:  p.intIn("page", DefaultPage, 1, 1_000_000),
		Limit: p.intIn("limit", DefaultLimit, 1, MaxLimit),
	}
}

func (p *Parser) intIn(name string, def, min, max int) int {
	v, ok := p.raw(name)
	if !ok {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < min || n > max {
		p.fail(name, "must be an integer between "+strconv.Itoa(min)+" and "+strconv.Itoa(max))
		return def
	}
	return n
}

// Search returns the trimmed keyword or "" when absent/empty.
func (p *Parser) Search() string {
	v, ok := p.raw("search")
	if !ok {
		return ""
	}
	if utf8.RuneCountInString(v) > MaxSearchLen {
		p.fail("search", "must be at most "+strconv.Itoa(MaxSearchLen)+" characters")
		return ""
	}
	return v
}

func (p *Parser) Sort(spec SortSpec) Sort {
	s := Sort{Column: spec.Allowed[spec.DefaultField], Desc: spec.DefaultDesc}
	if v, ok := p.raw("sort_by"); ok {
		col, allowed := spec.Allowed[v]
		if !allowed {
			p.fail("sort_by", "must be one of: "+strings.Join(sortedKeys(spec.Allowed), ", "))
		} else {
			s.Column = col
		}
	}
	if v, ok := p.raw("sort_order"); ok {
		switch strings.ToLower(v) {
		case "asc":
			s.Desc = false
		case "desc":
			s.Desc = true
		default:
			p.fail("sort_order", "must be asc or desc")
		}
	}
	return s
}

// OptionalID parses a positive integer filter such as category_id.
func (p *Parser) OptionalID(name string) *int64 {
	v, ok := p.raw(name)
	if !ok {
		return nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 1 {
		p.fail(name, "must be a positive integer")
		return nil
	}
	return &n
}

func (p *Parser) OptionalInt64(name string, min int64) *int64 {
	v, ok := p.raw(name)
	if !ok {
		return nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < min {
		p.fail(name, "must be an integer >= "+strconv.FormatInt(min, 10))
		return nil
	}
	return &n
}

func (p *Parser) OptionalBool(name string) *bool {
	v, ok := p.raw(name)
	if !ok {
		return nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil || (v != "true" && v != "false") {
		p.fail(name, "must be true or false")
		return nil
	}
	return &b
}

func (p *Parser) OptionalEnum(name string, allowed ...string) *string {
	v, ok := p.raw(name)
	if !ok {
		return nil
	}
	for _, a := range allowed {
		if v == a {
			return &v
		}
	}
	p.fail(name, "must be one of: "+strings.Join(allowed, ", "))
	return nil
}

// OptionalDate accepts YYYY-MM-DD (interpreted in loc) or RFC3339.
func (p *Parser) OptionalDate(name string, loc *time.Location) *time.Time {
	v, ok := p.raw(name)
	if !ok {
		return nil
	}
	if t, err := time.ParseInLocation(time.DateOnly, v, loc); err == nil {
		return &t
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return &t
	}
	p.fail(name, "must be a date (YYYY-MM-DD) or RFC3339 timestamp")
	return nil
}

// Conflict lets callers report cross-field problems such as min_price > max_price.
func (p *Parser) Conflict(field, msg string) { p.fail(field, msg) }

func (p *Parser) Err() error {
	if len(p.errs) == 0 {
		return nil
	}
	return apperror.InvalidQuery(p.errs)
}

func sortedKeys(m map[string]string) []string { return slices.Sorted(maps.Keys(m)) }
