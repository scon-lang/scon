package core_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestZeroJSONDependency enforces SIP 0003 Native Build Acceptance: neither
// internal/core nor cmd/scon-native may transitively import any JSON codec,
// YAML codec, MCP transport, or legacy draft reader.
func TestZeroJSONDependency(t *testing.T) {
	forbidden := []string{
		"encoding/json",
		"jsonschema",
		"yaml",
		"mcp",
		"internal/sconjson",
		"internal/scalar",
		"internal/typed",
		"internal/protocol",
	}
	for _, pkg := range []string{
		"github.com/scon-lang/scon/internal/core",
		"github.com/scon-lang/scon/cmd/scon-native",
	} {
		out, err := exec.Command("go", "list", "-buildvcs=false", "-f", `{{join .Deps "\n"}}`, pkg).CombinedOutput()
		if err != nil {
			t.Fatalf("go list %s failed: %v\n%s", pkg, err, out)
		}
		for _, dep := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			for _, bad := range forbidden {
				if strings.Contains(dep, bad) {
					t.Errorf("package %s transitively imports forbidden dependency %q", pkg, dep)
				}
			}
		}
	}
}

func TestNativeCLIBuildAndRun(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "scon-native")
	build := exec.Command("go", "build", "-buildvcs=false", "-trimpath", "-o", bin, "github.com/scon-lang/scon/cmd/scon-native")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build scon-native failed: %v\n%s", err, out)
	}

	counterFile := filepath.Join(tmp, "counter.scon")
	if err := os.WriteFile(counterFile, []byte(counterScon), 0o644); err != nil {
		t.Fatal(err)
	}

	// check
	out, err := exec.Command(bin, "check", counterFile).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "status=VALID") ||
		!strings.Contains(string(out), "contract_ir_hash=ffc64a4011caac56a1d7b50aa27b3addc6a5356af0f9769ab4072a726e416b45") {
		t.Fatalf("scon-native check failed: err=%v\n%s", err, out)
	}

	// verify
	out, err = exec.Command(bin, "verify", counterFile).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "status=Exhaustive") ||
		!strings.Contains(string(out), "reachable_states=3") {
		t.Fatalf("scon-native verify failed: err=%v\n%s", err, out)
	}

	// eval from initial state and from blocked state n=2
	out, err = exec.Command(bin, "eval", counterFile, "inc").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "status=Ok") || !strings.Contains(string(out), "post=n=1") {
		t.Fatalf("scon-native eval inc failed: err=%v\n%s", err, out)
	}
	cmd := exec.Command(bin, "eval", counterFile, "inc", "--state", "n=2")
	out, err = cmd.CombinedOutput()
	if err == nil || cmd.ProcessState.ExitCode() != 1 || !strings.Contains(string(out), "failure=requires.room") {
		t.Fatalf("scon-native eval blocked expected exit 1 with requires.room: err=%v\n%s", err, out)
	}

	// emit-smt and emit-lean (always available, zero JSON)
	out, err = exec.Command(bin, "emit-smt", counterFile).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "(set-logic QF_LIA)") {
		t.Fatalf("scon-native emit-smt failed: err=%v\n%s", err, out)
	}
	out, err = exec.Command(bin, "emit-lean", counterFile).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "theorem ensures_inc_grows") {
		t.Fatalf("scon-native emit-lean failed: err=%v\n%s", err, out)
	}
	if _, lookErr := exec.LookPath("z3"); lookErr == nil {
		out, err = exec.Command(bin, "verify-smt", counterFile).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "status=SymbolicUnsat") {
			t.Fatalf("scon-native verify-smt failed: err=%v\n%s", err, out)
		}
	}

	// replay trace (zero JSON)
	traceFile := filepath.Join(tmp, "counter.trace")
	traceData := "scon-trace 0.1\nbinding local-counter\n0 | n=0 | inc | - | Ok() | n=1\n1 | n=1 | inc | - | Ok() | n=2\n2 | n=2 | inc | - | Excluded:requires.room | n=2\n"
	if err := os.WriteFile(traceFile, []byte(traceData), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = exec.Command(bin, "replay", counterFile, traceFile).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "verdict=Conforms") ||
		!strings.Contains(string(out), "conforming=2") ||
		!strings.Contains(string(out), "excluded_indices=[2]") ||
		!strings.Contains(string(out), "receipt_id=") {
		t.Fatalf("scon-native replay failed: err=%v\n%s", err, out)
	}
}
