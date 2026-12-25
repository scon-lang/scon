package gogen

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	broken "github.com/scon-lang/scon/examples/guarantees/go/broken"
	discount "github.com/scon-lang/scon/examples/guarantees/go/discount"
	shipping "github.com/scon-lang/scon/examples/guarantees/go/shipping"
	"github.com/scon-lang/scon/internal/emit"
	"github.com/scon-lang/scon/internal/typed"
)

func example(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../../examples/guarantees/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func contract(t *testing.T, data []byte) *typed.Contract {
	t.Helper()
	c, err := typed.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGoArtifacts(t *testing.T) {
	driver, err := os.ReadFile("../worker/drivers/go.go.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"discount", "shipping", "broken"} {
		t.Run(name, func(t *testing.T) {
			c := contract(t, example(t, name+".scon"))
			ir := example(t, "translations/"+name+"/program.ir.json")
			source := example(t, "go/"+name+"/rule.go")
			var r Report
			if err := json.Unmarshal(example(t, "go/"+name+"/report.json"), &r); err != nil {
				t.Fatal(err)
			}
			for _, program := range [][]byte{nil, ir} {
				a, err := Generate(c, program)
				if err != nil {
					t.Fatal(err)
				}
				if a.Source != string(source) || a.SourceHash != emit.Digest(source) || a.Digest != c.Summary().Digest || a.IRHash != emit.Digest(ir) {
					t.Fatal("source or digest drift")
				}
				if a.SourceHash != r.SourceHash || a.IRHash != r.IRHash || a.Digest != r.Digest || r.DriverHash != emit.Digest(driver) {
					t.Fatal("stale example report")
				}
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, ir); err != nil {
				t.Fatal(err)
			}
			a, err := Generate(c, compact.Bytes())
			if err != nil || a.IRHash != emit.Digest(compact.Bytes()) || !strings.Contains(a.Source, a.IRHash) {
				t.Fatal("did not pin exact IR bytes", err)
			}
		})
	}
}

func TestRejectInvalidProgram(t *testing.T) {
	c := contract(t, example(t, "discount.scon"))
	for _, ir := range [][]byte{
		{}, []byte("{}"),
		example(t, "translations/changed-check/program.ir.json"),
		example(t, "translations/changed-threshold/program.ir.json"),
		example(t, "translations/shipping/program.ir.json"),
	} {
		if a, err := Generate(c, ir); err == nil || a.Source != "" {
			t.Fatal("emitted unchecked IR")
		}
	}
	graph, err := typed.Load(example(t, "checkout.scon"), example(t, "discount.scon"), example(t, "shipping.scon"))
	if err != nil {
		t.Fatal(err)
	}
	if a, err := Generate(graph, nil); err == nil || a.Source != "" {
		t.Fatal("dropped dependencies")
	}
}

func TestCompiledExamples(t *testing.T) {
	// Compare the checked-in source with independent pricing formulas.
	for x := int64(0); x <= 1_000_000; x++ {
		want := x
		if x >= 10000 {
			want = (9*x + 9) / 10
		}
		d := discount.Evaluate(x)
		if d.Status != "OK" || d.Output == nil || *d.Output != want || d.FailedCheck != "" {
			t.Fatal(x, d)
		}
		fee := int64(500)
		if x >= 5000 {
			fee = 0
		}
		s := shipping.Evaluate(x)
		if s.Status != "OK" || s.Output == nil || *s.Output != fee || s.FailedCheck != "" {
			t.Fatal(x, s)
		}
	}
	for _, x := range []int64{-1, 1_000_001} {
		d := discount.Evaluate(x)
		if d.Status != "OUT_OF_DOMAIN" || d.Output != nil || d.FailedCheck != "" {
			t.Fatal(d)
		}
	}
	d := broken.Evaluate(10000)
	if d.Status != "GUARANTEE_VIOLATION" || d.Output != nil || d.FailedCheck != "ensures.threshold_price" {
		t.Fatal(d)
	}
}
