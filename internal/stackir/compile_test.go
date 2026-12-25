package stackir

import (
	"bytes"
	"encoding/json"
	"math/big"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/scon-lang/scon/internal/typed"
)

func discount(t *testing.T) (*typed.Contract, []byte) {
	t.Helper()
	raw, err := os.ReadFile("../../examples/guarantees/discount.scon")
	if err != nil {
		t.Fatal(err)
	}
	c, err := typed.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	ir, err := Compile(c)
	if err != nil {
		t.Fatal(err)
	}
	return c, ir
}

func TestCompile(t *testing.T) {
	c, ir := discount(t)
	again, err := Compile(c)
	if err != nil || !bytes.Equal(ir, again) {
		t.Fatal("unstable IR", err)
	}
	var program Program
	if err := json.Unmarshal(ir, &program); err != nil {
		t.Fatal(err)
	}
	body := []string{"input", "push:10000", "ge", "input", "dup", "push:10", "mul", "push:100", "div", "sub", "input", "select"}
	if !slices.Equal(program.Body, body) || program.Digest != c.Summary().Digest || len(program.Checks) != 6 {
		t.Fatal(program)
	}
	for x, want := range map[int64]int64{0: 0, 9999: 9999, 10000: 9000, 10001: 9001, 1000000: 900000} {
		got := run(program.Body, big.NewInt(x), nil)
		if got.Cmp(big.NewInt(want)) != 0 {
			t.Errorf("at %d got %v, want %d", x, got, want)
		}
	}
	if Probe(c, ir) != nil {
		t.Fatal("unexpected discrepancy")
	}
}

func TestProbe(t *testing.T) {
	c, ir := discount(t)
	for _, tc := range []struct{ old, new, target string }{
		{"push:10000", "push:10001", "10000"},
		{"push:9000", "push:9001", "9000"},
	} {
		program := bytes.Replace(ir, []byte(tc.old), []byte(tc.new), 1)
		got := Probe(c, program)
		if got == nil || *got != (Witness{"10000", "9000", tc.target, "ensures.threshold_price"}) {
			t.Errorf("unexpected witness %v", got)
		}
	}
}

func TestRejectInvalidIR(t *testing.T) {
	c, ir := discount(t)
	for _, tc := range []struct{ old, new string }{
		{"{", `{"extra": [],`},
		{"{", `{"format": "scon-stack/1",`},
		{c.Summary().Digest, strings.Repeat("0", 64)},
		{"HKD", "USD"},
		{"scon-stack/1", "scon-stack/2"},
		{"ensures.no_increase", "ensures.threshold_price"},
		{"ensures.no_increase", "unsafe"},
		{`"input",`, `"output",`},
		{`"push:100",`, `"push:0",`},
		{`"push:100",`, `"input",`},
		{"push:10", "push:01"},
		{"push:10", "push:-1"},
		{"push:10000", "push:9223372036854775808"},
		{"push:10", "unknown"},
		{`"select"`, `"dup"`},
		{`"ge"`, `"add"`},
		{`"ge"`, `"and"`},
		{`"input",`, `"dup",`},
		{`"input",`, `"sub",`},
		{`"true"`, `"output"`},
		{`"true"`, `"output","output"`},
	} {
		bad := bytes.Replace(ir, []byte(tc.old), []byte(tc.new), 1)
		if err := Validate(c, bad); err == nil || Probe(c, bad) != nil {
			t.Errorf("accepted %s replaced by %s", tc.old, tc.new)
		}
	}
	if Validate(c, make([]byte, MaxBytes+1)) == nil {
		t.Fatal("accepted oversized IR")
	}
}

func TestUnsupportedRate(t *testing.T) {
	c, _ := discount(t)
	source := strings.Replace(c.Source(), `["decimal", "0.10"]`, `["if", true, ["decimal", "0.10"], ["decimal", "0.05"]]`, 1)
	dynamic, err := typed.Load([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compile(dynamic); err == nil {
		t.Fatal("expected a literal rate restriction")
	}
}
