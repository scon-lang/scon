package gogen

import (
	"context"
	"strings"
	"testing"
)

func TestGeneratedGoComparison(t *testing.T) {
	c := contract(t, example(t, "discount.scon"))
	a, err := Generate(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Verify(t.Context(), c, nil)
	if err != nil || r.Status != "EXHAUSTIVE_PASS" || r.Planned != 1_000_001 || r.Matched != r.Planned || r.Accepted != r.Matched ||
		r.Counterexample != nil || r.Build == "" || r.BinaryHash == "" || r.SourceHash != a.SourceHash {
		t.Fatalf("original: %+v, %v", r, err)
	}

	// Test-only compiler mutation. No public API accepts arbitrary Go source.
	a.Source = strings.Replace(a.Source, "if input >= 10000 {", "if input > 10000 {", 1)
	r = verify(t.Context(), c, a)
	w := r.Counterexample
	if r.Status != "MISMATCH" || r.Visited != 1_000_001 || r.Matched != 1_000_000 || r.Violations != 0 ||
		w == nil || w.Input != "10000" || w.SCON.Status != "OK" || w.SCON.Output != "9000" ||
		w.Go.Status != "GUARANTEE_VIOLATION" || w.Go.Output != "" || w.Go.FailedCheck != "ensures.threshold_price" {
		t.Fatalf("changed Go: %+v, %+v", r, w)
	}
}

func TestScalarPrograms(t *testing.T) {
	for _, tc := range []struct {
		name, raw      string
		size, excluded int64
	}{
		{"wide discount", `{
			"specification":"scon/draft-3","profile":"typed-pricing/1","rule":"test/wide","revision":"1",
			"description":"Wide rate and inclusive MaxInt64 endpoint","imports":{},
			"input":{"type":"Money","currency":"HKD","scale":"2","min":"92233720368547757.07","max":"92233720368547758.07"},
			"output":{"type":"Money","currency":"HKD","scale":"2","min":"0.00","max":"92233720368547758.07"},
			"expression":["discount_floor","input",["decimal","0.999999999"]],
			"guarantees":{
				"requires":{"minimum":["ge","input",["money","HKD","92233720368547757.08"]]},
				"ensures":{"price":["eq","output",["money","HKD","92233720.37"]]},
				"invariants":{"currency":["same_currency","input","output"]}},
			"examples":[{"input":{"currency":"HKD","amount":"92233720368547758.07"},"expected":{"currency":"HKD","amount":"92233720.37"}}]
		}`, 101, 1},
		{"nested decimals", `{
			"specification":"scon/draft-3","profile":"typed-pricing/1","rule":"test/decimal","revision":"2",
			"description":"No embedded source\npackage main\n//go:generate ignored","imports":{},
			"input":{"type":"Decimal","scale":"3","min":"0.000","max":"0.010"},
			"output":{"type":"Decimal","scale":"3","min":"0.000","max":"0.110"},
			"expression":["sub",["add","input",["if",["ge","input",["decimal","0.007"]],["decimal","0.100"],["decimal","0.050"]]],["decimal","0.010"]],
			"guarantees":{"requires":{"first":["ge","input",["decimal","0.002"]],"second":["ge","input",["decimal","0.001"]]},
			"ensures":{"combined":["and",["eq",true,["ge","output","input"]],["not",false]]},"invariants":{}},
			"examples":[{"input":"0.007","expected":"0.097"}]
		}`, 11, 2},
		{"integer zero", `{
			"specification":"scon/draft-3","profile":"typed-pricing/1","rule":"test/int","revision":"1",
			"description":"All delivered for free","imports":{},
			"input":{"type":"Integer","min":"10","max":"12"},"output":{"type":"Integer","min":"0","max":"0"},
			"expression":["integer","0"],"guarantees":{"requires":{},"ensures":{},"invariants":{"free":["eq","output",["integer","0"]]}},
			"examples":[{"input":"10","expected":"0"}]
		}`, 3, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := contract(t, []byte(tc.raw))
			a, err := Generate(c, nil)
			if err != nil || strings.Contains(a.Source, "//go:generate") {
				t.Fatal("unsafe generation", err)
			}
			r := verify(t.Context(), c, a)
			if r.Status != "EXHAUSTIVE_PASS" || r.Visited != tc.size || r.Matched != tc.size || r.Excluded != tc.excluded || r.Accepted != tc.size-tc.excluded {
				t.Fatalf("%+v, %+v", r, r.Counterexample)
			}
		})
	}
}

func TestIncompleteComparison(t *testing.T) {
	raw := example(t, "shipping.scon")
	c := contract(t, raw)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r, err := Verify(ctx, c, nil); err != nil || r.Status != "INCONCLUSIVE" || r.Visited != 0 {
		t.Fatal(err, r)
	}
	large := contract(t, []byte(strings.Replace(string(raw), "10000.00", "10000.01", 1)))
	r, err := Verify(t.Context(), large, nil)
	if err != nil || r.Status != "INCONCLUSIVE" || r.Visited != 0 || r.BinaryHash != "" {
		t.Fatal(err, r)
	}
}
