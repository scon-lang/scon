package core

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLeanInventoryFailsClosed(t *testing.T) {
	goals := []LeanObligation{{Name: "a"}, {Name: "b"}}
	a := "'SCON.a' depends on axioms: [propext, Quot.sound]\n"
	b := "'SCON.b' does not depend on any axioms\n"
	if _, err := leanInventory(a+b, goals); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{a, a + a + b, a + b + "warning", a + b + "'SCON.a' depends on axioms: [sorryAx]", a + strings.Replace(b, ".b", ".extra", 1), strings.Replace(a, "Quot.sound", "propext", 1) + b} {
		if _, err := leanInventory(bad, goals); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestSMTInvalidResponse(t *testing.T) {
	for _, raw := range []string{"()", "((a 2))", "((a 2)(a 3))", "((a 2)(b true)) extra", "((a 2)(b 01))", "((a 3)(b (- 0)))", "((a false)(c 2))"} {
		if _, ok := parseSMTValues(raw, []string{"a", "b"}); ok {
			t.Errorf("accepted %q", raw)
		}
	}
	if runtime.GOOS == "windows" {
		t.Skip("POSIX solver fixture")
	}
	sys, err := Load([]byte("scon 0.1\nsystem Z { feature check(x: Bool) -> Bool { result = x } }"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ status, model string }{
		{"echo unsat; exit 1", ""},
		{"echo unsat; echo failed >&2", ""},
		{"printf 'unsat\\nsat\\n'", ""},
		{"echo unknown", ""},
		{"echo sat", "echo '()'"},
		{"echo sat", "echo '((in__x 1))'"},
		{"echo sat", "echo '((in__x true))'"}, // evaluator does not reproduce a violation
	} {
		script := `#!/bin/sh
if [ "$1" = --version ]; then echo stub; exit; fi
request=$(cat)
case "$request" in
 *"admission witness"*"get-value"*) echo sat; echo '((in__x true))' ;;
 *"admission witness"*) echo sat ;;
 *"get-value"*) echo sat; ` + tc.model + `
 ;;
 *"inductive obligation"*) ` + tc.status + ` ;;
 *) echo unsat ;;
esac
`
		solver := filepath.Join(t.TempDir(), "solver")
		if err := os.WriteFile(solver, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		if rep := CheckSMT(context.Background(), sys, solver); rep.Status != SMTIncomplete || rep.Results[2].Diagnostic != "" {
			t.Errorf("accepted %+v: %+v", tc, rep)
		}
	}
}

func TestSMTRejectsContradictoryBaseCase(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX solver fixture")
	}
	// A valid invariant state admits hold, but the initializer is out of range.
	sys, err := Load([]byte(`scon 0.1
system BadInit {
 state n: Int[0..1] = 2
 feature hold() { unchanged n }
}`))
	if err != nil {
		t.Fatal(err)
	}
	if sys.Init().OK {
		t.Fatal("expected invalid initial state")
	}
	solver := filepath.Join(t.TempDir(), "solver")
	script := `#!/bin/sh
if [ "$1" = --version ]; then echo stub; exit; fi
case "$(cat)" in
 *"admission witness"*"get-value"*) echo sat; echo '((pre__n 0))' ;;
 *"admission witness"*) echo sat ;;
 *) echo unsat ;;
esac
`
	if err := os.WriteFile(solver, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	rep := CheckSMT(context.Background(), sys, solver)
	if rep.Status != SMTIncomplete || len(rep.Results) != 3 || !strings.Contains(rep.Results[0].Diagnostic, "disagrees") ||
		rep.Results[1].Diagnostic != "" || rep.Results[2].Diagnostic != "" {
		t.Fatalf("expected only the false base case to be rejected: %+v", rep)
	}
}

func TestLeanMissingEvidenceIsIncomplete(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX checker fixture")
	}
	sys, err := Load([]byte("scon 0.1\nsystem Z { feature check(x: Bool) -> Bool { result = x } }"))
	if err != nil {
		t.Fatal(err)
	}
	lean := filepath.Join(t.TempDir(), "lean")
	for _, response := range []string{
		"exit 0",
		"echo \"'SCON.init_fits' does not depend on any axioms\"",
		"echo \"'SCON.init_fits' depends on axioms: [sorryAx]\"",
		"echo 'unexpected warning' >&2",
	} {
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'Lean (version 4.19.0, test)'; exit; fi\n" + response + "\n"
		if err := os.WriteFile(lean, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		rep := CheckLean(context.Background(), sys, lean)
		if rep.Status != LeanIncomplete || rep.LeanVersion == "" || rep.Reason == "" {
			t.Fatalf("unexpected classification: %+v", rep)
		}
		for _, goal := range rep.Obligations {
			if goal.Status != "Generated" {
				t.Errorf("reported theorem outcome without evidence: %+v", goal)
			}
		}
	}
}
