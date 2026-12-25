package contract

import (
	"math"
	"os"
	"strings"
	"testing"
)

func TestDiscount(t *testing.T) {
	data, err := os.ReadFile("../../examples/discount/contract.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range map[int64]int64{0: 0, 9999: 9999, 10000: 9000, 10001: 9001, 10009: 9009, 10010: 9009, 1000000: 900000} {
		if got, err := c.Evaluate(x); err != nil || got != want {
			t.Errorf("%d: got %d, %v", x, got, err)
		}
	}
	for _, x := range []int64{-1, 1000001} {
		if _, err := c.Evaluate(x); err == nil {
			t.Errorf("accepted %d", x)
		}
	}
	for _, change := range [][2]string{
		{"min: 0", "min: -1"}, {"min: 0", "min: 0.1"}, {"min: 0, ", ""},
		{"denominator: 10", "denominator: 0"}, {"numerator: 1", "numerator: 11"},
		{"expected: 9000", "expected: 10000"}, {"version: 1", "version: 2"},
		{"version: 1", "version: 1\nunknown: true"}, {"version: 1", "version: 1\nversion: 1"},
		{"version: 1", "version: 1\n---"},
	} {
		if _, err := Load(strings.NewReader(strings.Replace(string(data), change[0], change[1], 1))); err == nil {
			t.Errorf("accepted %v", change)
		}
	}
}

func TestLargeProduct(t *testing.T) {
	c := Contract{max: math.MaxInt64, numerator: 2, denominator: 3}
	if got, err := c.Evaluate(math.MaxInt64); err != nil || got != 3074457345618258603 {
		t.Fatal(got, err)
	}
}
