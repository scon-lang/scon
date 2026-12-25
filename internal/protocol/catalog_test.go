package protocol

import (
	"os"
	"testing"

	"github.com/scon-lang/scon/internal/scalar"
)

func TestCatalog(t *testing.T) {
	data, err := os.ReadFile("../../examples/shipping.scon")
	if err != nil {
		t.Fatal(err)
	}
	r, err := scalar.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	h := r.SHA256()
	c, err := New(r, r)
	if err != nil || len(c.List().Contracts) != 1 {
		t.Fatal(err)
	}
	changed, err := scalar.Load(append(data, ' '))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(r, changed); err == nil {
		t.Error("accepted conflicting revision")
	}
	if _, err := c.Get(changed.SHA256()); err == nil {
		t.Error("accepted unknown digest")
	}
	d, err := c.Evaluate(h, "4999")
	if err != nil || d.Output != "5499" {
		t.Fatal(d, err)
	}
	d, err = c.Evaluate(h, "50001")
	if err != nil || d.Status != "OUT_OF_DOMAIN" || d.Output != "" {
		t.Fatal(d, err)
	}
	for _, bad := range []string{"-1", "-0", "+1", "01", "1.0", "0 ", "9223372036854775808", ""} {
		if _, err := c.Evaluate(h, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, tc := range []struct {
		a, b, status             string
		agree, legacy, candidate bool
	}{
		{"5000", "5000", "SAMPLED_PASS", true, true, true},
		{"5500", "5500", "MISMATCH", true, false, false},
		{"5000", "5500", "MISMATCH", false, true, false},
		{"5500", "5000", "MISMATCH", false, false, true},
	} {
		got, err := c.Compare(h, "5000", tc.a, tc.b)
		if err != nil || got.Status != tc.status || got.Expected != "5000" || got.Agree != tc.agree || got.LegacyMatches != tc.legacy || got.CandidateMatches != tc.candidate {
			t.Fatal(got, err)
		}
	}
}
