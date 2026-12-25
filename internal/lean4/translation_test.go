package lean4

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/scon-lang/scon/internal/stackir"
	"github.com/scon-lang/scon/internal/typed"
)

func TestIRPreflight(t *testing.T) {
	c := fixture(t, "discount")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		root   *typed.Contract
		ir     []byte
		status string
	}{
		{nil, nil, "UNSUPPORTED"},
		{fixture(t, "checkout", "discount", "shipping"), nil, "UNSUPPORTED"},
		{c, []byte{}, "INVALID_IR"},
		{c, []byte("{}"), "INVALID_IR"},
		{c, nil, "INCONCLUSIVE"},
	} {
		b := VerifyIR(ctx, tc.root, tc.ir)
		if b.Report.Status != tc.status || b.Checked != "" || len(b.Report.Theorems) > 0 || b.Report.Counterexample != nil {
			t.Fatal(b.Report)
		}
	}
}

func TestTranslation(t *testing.T) {
	ch := requireChecker(t)
	c := fixture(t, "discount")
	ir, err := stackir.Compile(c)
	if err != nil {
		t.Fatal(err)
	}
	change := func(from, to string) []byte {
		return bytes.Replace(ir, []byte(from), []byte(to), 1)
	}
	for _, tc := range []struct {
		name           string
		ir             []byte
		status, amount string
	}{
		{"discount", ir, "ALL_CHECKED", ""},
		{"threshold", change("push:10000", "push:10001"), "IR_MISMATCH", "10000"},
		{"guarantee", change("push:9000", "push:9001"), "IR_MISMATCH", "9000"},
		{"rename", change("ensures.no_increase", "ensures.renamed"), "IR_MISMATCH", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := VerifyIR(t.Context(), c, tc.ir)
			r := b.Report
			if r.Status != tc.status || b.Checked == "" || b.Checked != b.Source || r.CheckedHash != digest(b.Checked) ||
				r.Digest != c.Summary().Digest || r.IRHash != digest(string(tc.ir)) || !bytes.Equal(b.IR, tc.ir) {
				t.Fatalf("%+v", r)
			}
			proved := map[string]bool{}
			for _, g := range r.Theorems {
				proved[g.Name] = g.Status == "PROVED"
			}
			if !proved["SCON.compile_correct"] || !proved["SCON.rule_correct"] || !proved["SCON.decision_correct"] {
				t.Fatal(proved)
			}
			ok := tc.status == "ALL_CHECKED"
			if proved["SCON.artifact_matches"] != ok || proved["SCON.artifact_differs"] == ok ||
				proved["SCON.translation_correct"] != ok || proved["SCON.decision_equivalent"] != ok {
				t.Fatal(proved)
			}
			w := r.Counterexample
			if (tc.amount != "") != (w != nil) || proved["SCON.different_decisions"] != (w != nil) || proved["SCON.observed_results"] != (w != nil) {
				t.Fatal(r)
			}
			if w != nil && (w.Input != "10000" || w.Source != "9000" || w.Target != tc.amount || w.Rejected != "ensures.threshold_price") {
				t.Fatal(w)
			}
			if ok {
				policy, err := os.ReadFile("../../conformance/compiled_discount_policy.lean")
				if err != nil {
					t.Fatal(err)
				}
				output, err := ch.run(t.Context(), b.Checked+string(policy), "--stdin", "-DwarningAsError=true", "-DmaxHeartbeats=400000")
				if err != nil || !strings.Contains(output, "'Merchant.compiled_discount_policy'") || strings.Contains(output, "sorryAx") {
					t.Fatal(err, output)
				}
			}
		})
	}
}

func TestIRDataAndReformatting(t *testing.T) {
	requireChecker(t)
	// A document remains data even with quotes, a newline and Lean commands.
	c, err := typed.Load([]byte(`{
	  "specification":"scon/draft-3","profile":"typed-pricing/1","rule":"test/units","revision":"1",
	  "description":"\"\n#check Nat\n--","imports":{},
	  "input":{"type":"Decimal","scale":"3","min":"0.000","max":"2.000"},
	  "output":{"type":"Decimal","scale":"3","min":"0.000","max":"2.500"},
	  "expression":["sub",["add","input",["decimal","0.500"]],["decimal","0.125"]],
	  "guarantees":{"requires":{"minimum":["ge","input",["decimal","0.001"]]},
	    "ensures":{"combined":["and",["eq",true,["ge","output","input"]],["not",false]]},
	    "invariants":{}},
	  "examples":[{"input":"1.000","expected":"1.375"}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	ir, err := stackir.Compile(c)
	if err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, ir); err != nil {
		t.Fatal(err)
	}
	r := VerifyIR(t.Context(), c, compact.Bytes()).Report
	if r.Status != "ALL_CHECKED" || r.IRHash == digest(string(ir)) || r.IRHash != digest(compact.String()) || r.Diagnostic != "" {
		t.Fatal(r)
	}
}
