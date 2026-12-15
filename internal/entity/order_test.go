package entity

import (
	"errors"
	"math"
	"testing"
)

func TestPriceLines(t *testing.T) {
	lines, total, err := PriceLines(
		[]OrderLineInput{{ProductID: 1, Quantity: 3}, {ProductID: 2, Quantity: 2}},
		map[int64]int64{1: 5000, 2: 0},
	)
	if err != nil || total != 15000 || lines[0].Subtotal != 15000 || lines[0].UnitPrice != 5000 || lines[1].Subtotal != 0 {
		t.Fatalf("lines = %+v total = %d err = %v", lines, total, err)
	}
}

func TestPriceLinesOverflow(t *testing.T) {
	cases := map[string]struct {
		items  []OrderLineInput
		prices map[int64]int64
	}{
		"subtotal": {[]OrderLineInput{{1, 1000}}, map[int64]int64{1: math.MaxInt64 / 999}},
		"total":    {[]OrderLineInput{{1, 1}, {2, 1}}, map[int64]int64{1: math.MaxInt64, 2: 1}},
	}
	for name, tc := range cases {
		if _, _, err := PriceLines(tc.items, tc.prices); !errors.Is(err, ErrAmountOverflow) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, total, err := PriceLines([]OrderLineInput{{1, 1}}, map[int64]int64{1: math.MaxInt64}); err != nil || total != math.MaxInt64 {
		t.Errorf("exact max must be allowed: %d %v", total, err)
	}
}
