package lean4

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/scon-lang/scon/internal/typed"
)

func fixture(t *testing.T, names ...string) *typed.Contract {
	t.Helper()
	var files [][]byte
	for _, name := range names {
		raw, err := os.ReadFile("../../examples/guarantees/" + name + ".scon")
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, raw)
	}
	c, err := typed.Load(files[0], files[1:]...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGeneration(t *testing.T) {
	c := fixture(t, "discount")
	source, err := Generate(c)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Generate(c)
	if err != nil || source != again {
		t.Fatal("non-deterministic generation")
	}
	for _, want := range []string{c.Summary().Digest, "(0 ≤ x ∧ x ≤ 1000000)", "(x ≥ (10000 : Int))", "discountFloor x 10 100", "theorem ensures_threshold_price", "theorem domain_witness : admitted 9999", "theorem invariants_currency_preserved"} {
		if !strings.Contains(source, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, forbid := range []string{"sorry", "axiom ", "native_decide", "theorem requires_", "Subtract 10%"} {
		if strings.Contains(source, forbid) {
			t.Errorf("unexpected %q", forbid)
		}
	}
	if strings.Count(source, "#print axioms") != 7 {
		t.Fatal(source)
	}
}

func TestUnsupported(t *testing.T) {
	c := fixture(t, "checkout", "discount", "shipping")
	if _, err := Generate(c); err == nil {
		t.Fatal("silently dropped dependencies")
	}
	b := prove(t.Context(), c, func() (string, error) { t.Fatal("called Lean on unsupported root"); return "", nil })
	if b.Report.Status != "UNSUPPORTED" || b.Checked != "" || b.Source != "" {
		t.Fatal(b)
	}
}

func TestNoChecker(t *testing.T) {
	c := fixture(t, "discount")
	missing := func() (string, error) { return "", errors.New("no Lean") }
	b := prove(t.Context(), c, missing)
	if b.Report.Status != "INCONCLUSIVE" || b.Checked != "" || b.Report.CheckedHash != "" {
		t.Fatal(b.Report)
	}
	for _, g := range b.Report.Theorems {
		if g.Status == "PROVED" {
			t.Fatal(g)
		}
	}
}

func TestAxioms(t *testing.T) {
	for _, bad := range []string{"", "depends on axioms: [sorryAx]", "depends on axioms: [propext, unsafePromise]", "depends on axioms: [Lean.ofReduceBool]"} {
		if _, ok := axioms(bad); ok {
			t.Fatal(bad)
		}
	}
	if a, ok := axioms("depends on axioms: [propext, Quot.sound]"); !ok || len(a) != 2 {
		t.Fatal(a)
	}
}

func requireChecker(t *testing.T) checker {
	t.Helper()
	path, err := checkerPath()
	ch := checker{path, t.TempDir()}
	if err == nil {
		var version string
		version, err = ch.run(t.Context(), "", "--short-version")
		if err == nil && version != Version {
			err = errors.New("wrong Lean version")
		}
	}
	if err != nil {
		if os.Getenv("SCON_REQUIRE_LEAN") == "1" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	return ch
}

func TestLean(t *testing.T) {
	ch := requireChecker(t)
	for _, tc := range []struct {
		name, status string
		count        int
	}{
		{"discount", "ALL_CHECKED", 7}, {"shipping", "ALL_CHECKED", 4}, {"broken", "UNPROVED", 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := Prove(t.Context(), fixture(t, tc.name))
			r := b.Report
			if r.Status != tc.status || len(r.Theorems) != tc.count || b.Checked == "" || r.SourceHash != digest(b.Source) || r.CheckedHash != digest(b.Checked) {
				t.Fatalf("%+v", r)
			}
			var failed []string
			for _, g := range r.Theorems {
				if g.Status != "PROVED" {
					failed = append(failed, g.Property)
				}
				if strings.Contains(b.Checked, "theorem "+strings.TrimPrefix(g.Name, "SCON.")+" ") != (g.Status == "PROVED") {
					t.Fatal(g)
				}
			}
			if tc.name == "broken" {
				if !reflect.DeepEqual(failed, []string{"threshold_price", "when_discount_applies"}) {
					t.Fatal(failed)
				}
			} else if len(failed) > 0 || b.Source != b.Checked {
				t.Fatal(r)
			}
			if tc.name == "shipping" {
				return
			}
			// An independent arithmetic specification checks the entire range, even
			// if the generated admission predicate or the model narrows accidentally.
			policy, err := os.ReadFile("../../conformance/discount_policy.lean")
			if err != nil {
				t.Fatal(err)
			}
			output, err := ch.run(t.Context(), b.Checked+string(policy), "--stdin", "-DwarningAsError=true")
			if tc.name == "discount" {
				if err != nil || !strings.Contains(output, "'Merchant.discount_policy'") || strings.Contains(output, "sorryAx") {
					t.Fatal(output, err)
				}
			} else if err == nil || !strings.Contains(output, "unsolved goals") {
				t.Fatal(output, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	b := Prove(ctx, fixture(t, "discount"))
	if b.Checked != "" || b.Report.Status != "INCONCLUSIVE" {
		t.Fatal(b.Report)
	}
}

func TestLargeDomain(t *testing.T) {
	requireChecker(t)
	// No enumeration, and the admission requirement is essential to the claim.
	c, err := typed.Load([]byte(`{
  "specification":"scon/draft-3","profile":"typed-pricing/1","rule":"test/identity","revision":"1",
  "description":"#eval malicious_text","imports":{},
  "input":{"type":"Integer","min":"0","max":"9223372036854775807"},
  "output":{"type":"Integer","min":"0","max":"9223372036854775807"},
  "expression":"input",
  "guarantees":{"requires":{"minimum":["ge","input",["integer","12"]]},
  "ensures":{"minimum_preserved":["ge","output",["integer","12"]]},"invariants":{"unchanged":["eq","input","output"]}},
  "examples":[{"input":"12","expected":"12"}]
 }`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Verify(t.Context()).Status != "INCONCLUSIVE" {
		t.Fatal("expected enumeration to decline")
	}
	b := Prove(t.Context(), c)
	if b.Report.Status != "ALL_CHECKED" || strings.Contains(b.Source, "malicious_text") {
		t.Fatalf("%+v", b.Report)
	}
}
