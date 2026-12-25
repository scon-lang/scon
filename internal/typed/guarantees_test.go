package typed

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

func guaranteeFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../examples/guarantees/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func loadRules(t *testing.T, root []byte, deps ...[]byte) *Contract {
	t.Helper()
	c, err := Load(root, deps...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestExhaustiveDiscount(t *testing.T) {
	data := guaranteeFile(t, "discount.scon")
	c := loadRules(t, data)
	report := c.Verify(t.Context())
	if report.Status != "EXHAUSTIVE_PASS" || report.Completed != 1000001 || report.Visited != report.Completed || report.Planned != report.Completed || len(report.Coverage) != 6 {
		t.Fatal(report)
	}
	for _, p := range report.Coverage {
		if p.Checked != 1000001 || p.Failed != 0 || p.Property.Digest != c.Summary().Digest {
			t.Fatal(p)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := c.Verify(ctx); r.Status != "INCONCLUSIVE" || r.Visited != 0 || r.Reason == "" {
		t.Fatal(r)
	}
}

func TestCounterexampleReplay(t *testing.T) {
	c := loadRules(t, guaranteeFile(t, "broken.scon"))
	r := c.Verify(t.Context())
	if r.Status != "MISMATCH" || r.Counterexample == nil || r.Visited != 10001 || r.Completed != 10000 {
		t.Fatal(r)
	}
	ce := r.Counterexample
	if ce.Failure.Property.Name != "threshold_price" || ce.Failure.Property.Phase != "ensures" {
		t.Fatal(ce)
	}
	data, _ := json.Marshal(ce.RootInput)
	d, err := c.Evaluate(data)
	if err != nil || d.Status != "GUARANTEE_VIOLATION" || d.Output != nil || !reflect.DeepEqual(*d.Failure, ce.Failure) {
		t.Fatal(d, err)
	}
	if d.Checks[len(d.Checks)-1].Passed || d.Failure.Observed.(object)["amount"] != "100.00" {
		t.Fatal(d)
	}
	fixed := loadRules(t, guaranteeFile(t, "discount.scon"))
	d, err = fixed.Evaluate(data)
	if err != nil || d.Status != "OK" || d.Output.(object)["amount"] != "90.00" {
		t.Fatal(d, err)
	}
}

func TestCheckoutGuarantees(t *testing.T) {
	root := guaranteeFile(t, "checkout.scon")
	pricing := guaranteeFile(t, "discount.scon")
	shipping := guaranteeFile(t, "shipping.scon")
	c := loadRules(t, root, pricing, shipping)
	if c.Summary().Properties != 12 {
		t.Fatal(c.Summary())
	}
	if r := c.Verify(t.Context()); r.Status != "INCONCLUSIVE" || !strings.Contains(r.Reason, "DateTime") || r.Visited != 0 {
		t.Fatal(r)
	}
	data := guaranteeFile(t, "order.json")
	d, err := c.Evaluate(data)
	if err != nil || d.Status != "OK" || len(d.Checks) != 12 || d.Output.(object)["amount"] != "90.01" {
		t.Fatal(d, err)
	}
	d, err = c.Evaluate(change(t, data, "100.01", "0.00"))
	if err != nil || d.Status != "PRECONDITION_FAILED" || len(d.Checks) != 1 || d.Output != nil || d.Failure.Observed != nil {
		t.Fatal(d, err)
	}
	guestPickup := change(t, change(t, data, "member", "guest"), "false", "true")
	d, err = c.Evaluate(guestPickup)
	if err != nil || d.Status != "OK" || len(d.Checks) != 4 {
		t.Fatal(d, err)
	}
	// The intentionally broken child passes its own examples and the parent's.
	// At the untested threshold it must stop the enclosing add immediately.
	bug := guaranteeFile(t, "broken.scon")
	root = change(t, root, "example.merchant/fixed_discount", "example.lab/threshold_bug")
	root = change(t, root, fmt.Sprintf("%x", sha256.Sum256(pricing)), fmt.Sprintf("%x", sha256.Sum256(bug)))
	c = loadRules(t, root, bug, shipping)
	d, err = c.Evaluate(change(t, data, "100.01", "100.00"))
	if err != nil || d.Status != "GUARANTEE_VIOLATION" || d.Output != nil || d.Failure.Property.Rule != "example.lab/threshold_bug" {
		t.Fatal(d, err)
	}
	for _, p := range d.Checks {
		if p.Property.Rule == "example.merchant/shipping_fee" {
			t.Fatal("continued after failure")
		}
	}
}

const boolRule = `{
 "specification":"scon/draft-3","profile":"typed-pricing/1",
 "rule":"test/identity","revision":"1","description":"Boolean identity",
 "input":{"type":"Boolean"},"output":{"type":"Boolean"},
 "imports":{},"expression":"input",
 "guarantees":{"requires":{"enabled":"input"},"ensures":{},"invariants":{"preserved":["eq","input","output"]}},
 "examples":[{"input":true,"expected":true}]
}`

func TestExclusionIsLocalToRoot(t *testing.T) {
	child := []byte(boolRule)
	c := loadRules(t, child)
	r := c.Verify(t.Context())
	if r.Status != "EXHAUSTIVE_PASS" || r.Excluded != 1 || r.Completed != 1 || r.Visited != 2 || r.Coverage[1].Checked != 1 {
		t.Fatal(r)
	}
	importMap := fmt.Sprintf(`"imports":{"child":{"rule":"test/identity","revision":"1","sha256":"%x"}}`, sha256.Sum256(child))
	parent := change(t, child, "test/identity", "test/parent")
	parent = change(t, parent, `"imports":{}`, importMap)
	parent = change(t, parent, `"enabled":"input"`, `"enabled":true`)
	parent = change(t, parent, `"expression":"input"`, `"expression":["call","child","input"]`)
	c = loadRules(t, parent, child)
	r = c.Verify(t.Context())
	if r.Status != "MISMATCH" || r.Excluded != 0 || r.Counterexample == nil || r.Counterexample.Failure.Property.Phase != "requires" || r.Counterexample.RootInput != false {
		t.Fatal(r)
	}
	d, err := c.Evaluate([]byte("false"))
	if err != nil || d.Status != "GUARANTEE_VIOLATION" || d.Failure.Observed != nil {
		t.Fatal(d, err)
	}
}

func TestRejectInvalidClauses(t *testing.T) {
	for _, pair := range [][2]string{
		{`"enabled":"input"`, `"enabled":"output"`},
		{`"enabled":"input"`, `"enabled":["integer","1"]`},
		{`"enabled":"input"`, `"enabled":["if",true,true,["call","other","input"]]`},
		{`"enabled":"input"`, `"enabled":false`},
		{`"enabled"`, `"preserved"`},
		{`"invariants"`, `"unexpected"`},
		{`"preserved":["eq","input","output"]`, `"preserved":false`},
		{`"preserved":["eq","input","output"]`, ""},
		{`"eq"`, `"same_currency"`},
		{`"expression":"input"`, `"expression":"output"`},
		{`"expression":"input"`, `"expression":["not","input"]`},
		{"scon/draft-3", "scon/draft-2"},
	} {
		data := change(t, []byte(boolRule), pair[0], pair[1])
		if _, err := Load(data); err == nil {
			t.Errorf("accepted replacement %+v", pair)
		}
	}
}

func TestInvariantViolation(t *testing.T) {
	data := change(t, []byte(boolRule), `"enabled":"input"`, `"enabled":true`)
	data = change(t, data, `"expression":"input"`, `"expression":true`)
	c := loadRules(t, data)
	r := c.Verify(t.Context())
	if r.Status != "MISMATCH" || r.Counterexample.Failure.Property.Phase != "invariants" || r.Counterexample.Failure.Observed != true {
		t.Fatal(r)
	}
}

func TestDomainEnumeration(t *testing.T) {
	record := typ{kind: "Record", fields: map[string]typ{
		"amount": {kind: "Decimal", scale: 2, lo: math.MaxInt64 - 1, hi: math.MaxInt64},
		"level":  {kind: "Enum", members: []string{"a", "b", "c"}},
		"flag":   boolean,
	}}
	plan, err := record.domain()
	if err != nil || plan.size != 12 {
		t.Fatal(plan.size, err)
	}
	seen := map[string]bool{}
	for i := range plan.size {
		v := record.wire(plan.at(i))
		if _, err := record.read(v); err != nil {
			t.Fatal(v, err)
		}
		data, _ := json.Marshal(v)
		seen[string(data)] = true
	}
	if len(seen) != 12 {
		t.Fatal(seen)
	}
	for _, hi := range []int64{1_000_000, math.MaxInt64} {
		record.fields["amount"] = typ{kind: "Integer", hi: hi}
		if _, err := record.domain(); err == nil {
			t.Fatal("oversize record domain accepted")
		}
	}
}
