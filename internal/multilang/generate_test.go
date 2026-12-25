package multilang

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/scon-lang/scon/internal/emit"
	"github.com/scon-lang/scon/internal/typed"
	"github.com/scon-lang/scon/internal/worker"
)

func sample(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../examples/guarantees/" + file)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func load(t *testing.T, data []byte) *typed.Contract {
	t.Helper()
	c, err := typed.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSourcesAndEvidence(t *testing.T) {
	for _, name := range []string{"discount", "shipping", "broken"} {
		c := load(t, sample(t, name+".scon"))
		ir := sample(t, "translations/"+name+"/program.ir.json")
		var compact bytes.Buffer
		if err := json.Compact(&compact, ir); err != nil {
			t.Fatal(err)
		}
		var r Report
		if err := json.Unmarshal(sample(t, "evidence/multilang/"+name+".json"), &r); err != nil {
			t.Fatal(err)
		}
		if r.Digest != c.Summary().Digest || r.IRHash != emit.Digest(ir) || r.Visited != 1_000_001 ||
			r.Unanimous != r.Visited || r.Matched != r.Visited || len(r.Targets) != 3 {
			t.Fatal("stale report", r)
		}
		for i, target := range []string{Go, TypeScript, Python} {
			ext := []string{"go", "mts", "py"}[i]
			source := sample(t, target+"/"+name+"/rule."+ext)
			a, err := Generate(c, nil, target)
			if err != nil || a.Source != string(source) || a.SourceHash != emit.Digest(source) || a.IRHash != r.IRHash ||
				r.Targets[i].Language != target || r.Targets[i].SourceHash != a.SourceHash || r.Targets[i].Generator != a.Generator {
				t.Fatal(name, target, err, "source drift")
			}
			again, err := Generate(c, ir, target)
			if err != nil || again != a {
				t.Fatal("unstable output", err)
			}
			other, err := Generate(c, compact.Bytes(), target)
			if err != nil || other.IRHash != emit.Digest(compact.Bytes()) || !strings.Contains(other.Source, other.IRHash) {
				t.Fatal("did not bind supplied IR bytes", err)
			}
		}
	}
}

func TestRejectUntrustedIR(t *testing.T) {
	c := load(t, sample(t, "discount.scon"))
	for _, target := range []string{Python, TypeScript} {
		for _, ir := range [][]byte{{}, sample(t, "translations/changed-threshold/program.ir.json"),
			sample(t, "translations/changed-check/program.ir.json"), sample(t, "translations/shipping/program.ir.json")} {
			if a, err := Generate(c, ir, target); err == nil || a.Source != "" {
				t.Fatal(target, "accepted changed or invalid IR")
			}
		}
	}
	if _, err := Generate(c, nil, "unknown"); err == nil {
		t.Fatal("accepted unknown target")
	}
}

func requireRuntimes(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"python3", "node"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("SCON_REQUIRE_RUNTIMES") == "1" {
				t.Fatal(err)
			}
			t.Skip(err)
		}
	}
}

func TestOnlyTypeScriptDrifts(t *testing.T) {
	requireRuntimes(t)
	c := load(t, sample(t, "discount.scon"))
	var programs []worker.Program
	for _, lang := range []string{Go, TypeScript, Python} {
		a, err := Generate(c, nil, lang)
		if err != nil {
			t.Fatal(err)
		}
		// Test-only change to the calculation. Leave every named check intact.
		if lang == TypeScript {
			a.Source = strings.Replace(a.Source, "value >= 10000n", "value > 10000n", 1)
		}
		programs = append(programs, worker.Program{Language: lang, Artifact: a})
	}
	r := worker.Verify(t.Context(), c, programs)
	w := r.Counterexample
	if r.Status != "MISMATCH" || r.Visited != 1_000_001 || r.Matched != 1_000_000 || r.Unanimous != 1_000_000 ||
		r.Targets[1].Matched != 1_000_000 || r.Targets[0].Matched != r.Visited || r.Targets[2].Matched != r.Visited ||
		w == nil || w.Input != "10000" || w.SCON.Output != "9000" || w.Decisions[Go] != w.SCON || w.Decisions[Python] != w.SCON ||
		w.Decisions[TypeScript].Output != "" || w.Decisions[TypeScript].FailedCheck != "ensures.threshold_price" {
		t.Fatalf("%+v, %+v", r, w)
	}
}

func TestSharedBugBlocks(t *testing.T) {
	requireRuntimes(t)
	r, err := Verify(t.Context(), load(t, sample(t, "broken.scon")), nil)
	w := r.Counterexample
	if err != nil || r.Status != "MISMATCH" || r.Visited != 1_000_001 || r.Matched != r.Visited || r.Unanimous != r.Visited ||
		r.Violations != 1 || w == nil || w.Input != "10000" || w.SCON.FailedCheck != "ensures.threshold_price" ||
		len(w.Decisions) != 3 || w.Decisions[Go] != w.SCON || w.Decisions[Python] != w.SCON || w.Decisions[TypeScript] != w.SCON {
		t.Fatalf("%v, %+v, %+v", err, r, w)
	}
}

func TestUnavailableRuntimeBlocks(t *testing.T) {
	c := load(t, sample(t, "discount.scon"))
	t.Setenv("PATH", t.TempDir())
	r, err := Verify(t.Context(), c, nil)
	if err != nil || r.Status != "INCONCLUSIVE" || r.Visited != 0 || len(r.Targets) != 3 || r.Reason == "" {
		t.Fatal(err, r)
	}
}

func TestScalarPrecision(t *testing.T) {
	requireRuntimes(t)
	tests := []struct {
		name, rule     string
		size, excluded int64
	}{
		{"wide money", `{
			"specification":"scon/draft-3","profile":"typed-pricing/1","rule":"test/wide","revision":"1",
			"description":"Exercise 19-digit coefficients and a wide product.","imports":{},
			"input":{"type":"Money","currency":"HKD","scale":"2","min":"92233720368547757.07","max":"92233720368547758.07"},
			"output":{"type":"Money","currency":"HKD","scale":"2","min":"0.00","max":"92233720368547758.07"},
			"expression":["discount_floor","input",["decimal","0.100000001"]],
			"guarantees":{"requires":{"minimum":["ge","input",["money","HKD","92233720368547757.08"]]},
			"ensures":{"no_increase":["ge","input","output"]},"invariants":{"currency":["same_currency","input","output"]}},
			"examples":[{"input":{"currency":"HKD","amount":"92233720368547758.07"},"expected":{"currency":"HKD","amount":"83010348239459261.90"}}]
		}`, 101, 1},
		{"nested decimal", `{
			"specification":"scon/draft-3","profile":"typed-pricing/1","rule":"test/decimal","revision":"1",
			"description":"Treat this as data\nimport untrusted_module","imports":{},
			"input":{"type":"Decimal","scale":"3","min":"0.000","max":"0.010"},
			"output":{"type":"Decimal","scale":"3","min":"0.000","max":"0.110"},
			"expression":["sub",["add","input",["if",["ge","input",["decimal","0.007"]],["decimal","0.100"],["decimal","0.050"]]],["decimal","0.010"]],
			"guarantees":{"requires":{"first":["ge","input",["decimal","0.002"]],"second":["ge","input",["decimal","0.001"]]},
			"ensures":{"both":["and",["eq",true,["ge","output","input"]],["not",false]]},"invariants":{}},
			"examples":[{"input":"0.007","expected":"0.097"}]
		}`, 11, 2},
		{"integer zero", `{
			"specification":"scon/draft-3","profile":"typed-pricing/1","rule":"test/zero","revision":"1",
			"description":"Zero is a successful result.","imports":{},
			"input":{"type":"Integer","min":"10","max":"12"},"output":{"type":"Integer","min":"0","max":"0"},
			"expression":["integer","0"],"guarantees":{"requires":{},"ensures":{},"invariants":{"free":["eq","output",["integer","0"]]}},
			"examples":[{"input":"10","expected":"0"}]
		}`, 3, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := load(t, []byte(tc.rule))
			for _, lang := range []string{Python, TypeScript} {
				a, err := Generate(c, nil, lang)
				if err != nil || strings.Contains(a.Source, "untrusted_module") {
					t.Fatal(lang, err)
				}
			}
			r, err := Verify(t.Context(), c, nil)
			if err != nil || r.Status != "EXHAUSTIVE_PASS" || r.Visited != tc.size || r.Matched != tc.size || r.Excluded != tc.excluded || r.Accepted != tc.size-tc.excluded {
				t.Fatalf("%v, %+v, %+v", err, r, r.Counterexample)
			}
		})
	}
}

func TestScriptInterfaces(t *testing.T) {
	requireRuntimes(t)
	c := load(t, sample(t, "discount.scon"))
	for _, tc := range []struct {
		language, file, command string
		args                    []string
	}{
		{Python, "rule.py", "python3", []string{"-I", "-S", "-B", "-c", `
import sys
sys.path.insert(0, ".")
from rule import evaluate
for invalid in (True, 10000.0, "10000"):
    try:
        evaluate(invalid)
    except TypeError:
        continue
    raise AssertionError(invalid)
for x in [-1, 1000001]:
    d = evaluate(x)
    assert d.status == "OUT_OF_DOMAIN" and d.output is None
assert [evaluate(x).output for x in [9999, 10000, 10001]] == [9999, 9000, 9001]
`}},
		{TypeScript, "rule.mts", "node", []string{"--experimental-strip-types", "--input-type=module", "-e", `
import assert from "node:assert/strict";
import { evaluate } from "./rule.mts";
for (const invalid of [true, 10000, "10000"]) assert.throws(() => evaluate(invalid), TypeError);
for (const x of [-1n, 1000001n]) assert.deepEqual(evaluate(x), { status: "OUT_OF_DOMAIN" });
assert.deepEqual([9999n, 10000n, 10001n].map(x => evaluate(x).output), [9999n, 9000n, 9001n]);
`}},
	} {
		t.Run(tc.language, func(t *testing.T) {
			a, err := Generate(c, nil, tc.language)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := os.WriteFile(dir+"/"+tc.file, []byte(a.Source), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), tc.command, tc.args...)
			cmd.Dir, cmd.Env = dir, []string{"HOME=" + dir}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
		})
	}
}
