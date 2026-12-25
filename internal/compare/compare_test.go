package compare

import (
	"os"
	"testing"

	"github.com/scon-lang/scon/internal/contract"
)

func TestSample(t *testing.T) {
	f, err := os.Open("../../examples/discount/contract.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := contract.Load(f)
	if err != nil {
		t.Fatal(err)
	}
	plan := []int64{9999, 10000, 10001}
	good := []Result{{9999, 9999}, {10000, 9000}, {10001, 9001}}
	bad := []Result{{9999, 9999}, {10000, 10000}, {10001, 9001}}
	for _, tc := range []struct {
		name                                       string
		a, b                                       []Result
		status                                     string
		checked, diff, legacy, candidate, failures int
	}{
		{"fixed", good, good, SampledPass, 3, 0, 0, 0, 0},
		{"boundary", good, bad, Mismatch, 3, 1, 0, 1, 1},
		{"shared", bad, bad, Mismatch, 3, 0, 1, 1, 1},
		{"legacy", bad, good, Mismatch, 3, 1, 1, 0, 1},
		{"truncated", good, bad[:2], Inconclusive, 2, 1, 0, 1, 1},
		{"extra", append(good, good[0]), good, Inconclusive, 3, 0, 0, 0, 0},
		{"reordered", good, good[1:], Inconclusive, 0, 0, 0, 0, 0},
		{"duplicate", good, []Result{good[0], good[0], good[2]}, Inconclusive, 1, 0, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Sample(c, plan, tc.a, tc.b)
			if r.Status != tc.status || r.Checked != tc.checked || r.Different != tc.diff || r.LegacyViolations != tc.legacy || r.CandidateViolations != tc.candidate || len(r.Failures) != tc.failures {
				t.Fatalf("%+v", r)
			}
			if tc.failures > 0 && (r.Failures[0].Input != 10000 || r.Failures[0].Expected != 9000) {
				t.Fatal(r.Failures)
			}
		})
	}
	for _, xs := range [][]int64{nil, {0, 0}, {-1}} {
		rows := make([]Result, len(xs))
		for i, x := range xs {
			rows[i].Input = x
		}
		if r := Sample(c, xs, rows, rows); r.Status != Inconclusive {
			t.Fatal(r)
		}
	}
}
