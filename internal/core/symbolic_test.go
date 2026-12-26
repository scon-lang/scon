package core_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/scon-lang/scon/internal/core"
)

func TestEmitSMTAndLeanRejectRelations(t *testing.T) {
	for _, src := range []string{routerScon, schedulerScon} {
		sys := mustLoad(t, src)
		if _, err := core.EmitSMT(sys); err == nil {
			t.Errorf("%s: EmitSMT unexpectedly accepted behavioral relation", sys.Name)
		}
		if rep := core.CheckSMT(context.Background(), sys, ""); rep.Status != core.SMTUnsupported {
			t.Errorf("%s: CheckSMT got %s, want Unsupported", sys.Name, rep.Status)
		}
		if _, err := core.EmitLean(sys); err == nil {
			t.Errorf("%s: EmitLean unexpectedly accepted behavioral relation", sys.Name)
		}
		if rep := core.CheckLean(context.Background(), sys, ""); rep.Status != core.LeanUnsupported {
			t.Errorf("%s: CheckLean got %s, want Unsupported", sys.Name, rep.Status)
		}
	}
}

func TestEmitSMTStructureAndDeterminism(t *testing.T) {
	price := mustLoad(t, priceScon)
	p1, err := core.EmitSMT(price)
	if err != nil {
		t.Fatalf("EmitSMT(Price) failed: %v", err)
	}
	p2, err := core.EmitSMT(price)
	if err != nil {
		t.Fatalf("EmitSMT(Price) second call failed: %v", err)
	}
	if len(p1.Obligations) != 3 || p1.Obligations[1].Script != p2.Obligations[1].Script {
		t.Fatalf("EmitSMT(Price) not deterministic or wrong obligation count: %d", len(p1.Obligations))
	}
	indScript := p1.Obligations[1].Script
	if !strings.Contains(indScript, "(set-logic QF_LIA)") || !strings.Contains(indScript, "__div_q_1") {
		t.Fatalf("expected QF_LIA and hoisted div_floor quotient in script:\n%s", indScript)
	}
}

func TestCheckSMTLiveWithZ3(t *testing.T) {
	z3Path, err := exec.LookPath("z3")
	if err != nil {
		if os.Getenv("SCON_REQUIRE_Z3") == "1" {
			t.Fatal("Z3 required")
		}
		t.Skip("z3 not installed on PATH")
	}

	// 1. All valid reference models must verify as SymbolicUnsat, including
	//    huge-domain Transfer (10^12 balances — impossible for explicit BFS!)
	//    and Price (exact div_floor over 1,000,001 cents).
	hugeTransfer := `scon 0.1
system HugeTransfer {
  state a: Int[0..1000000000000] = 1000000000000
  state b: Int[0..1000000000000] = 0
  invariant total: a + b == 1000000000000
  feature move(m: Int[1..1000000000000]) {
    requires funds: m <= pre.a
    next a = pre.a - m
    next b = pre.b + m
    ensures credit: post.b - pre.b == m
  }
}
`
	validSystems := []struct {
		name string
		src  string
	}{
		{"Counter", counterScon},
		{"Transfer", transferScon},
		{"HugeTransfer", hugeTransfer},
		{"Risk", riskScon},
		{"Access", accessScon},
		{"Door", doorScon},
		{"Robot", robotScon},
		{"Entry", entryScon},
		{"Price", priceScon},
	}

	for _, tc := range validSystems {
		sys := mustLoad(t, tc.src)
		rep := core.CheckSMT(context.Background(), sys, z3Path)
		if rep.Status != core.SMTSymbolicUnsat {
			t.Fatalf("%s: CheckSMT got %s (%s), results=%+v", tc.name, rep.Status, rep.Reason, rep.Results)
		}
		if rep.SolverVersion == "" {
			t.Errorf("%s: missing SolverVersion", tc.name)
		}
	}

	// 2. Broken models must report InductiveCounterexample AND replay the
	//    exact violation phase/label through the Go evaluator.
	brokenCases := []struct {
		name    string
		src     string
		wantKey string
	}{
		{"Counter.unguarded", strings.ReplaceAll(counterScon, "    requires room: pre.n < 2\n", ""), "range.n"},
		{"Transfer.shortCredit", strings.ReplaceAll(transferScon, "next b = pre.b + m", "next b = pre.b + m - 1"), "ensures.credit"},
		{"Risk.cap11", strings.ReplaceAll(riskScon, "x + y <= 10", "x + y <= 11"), "ensures.cap"},
		{"Entry.rewind", strings.ReplaceAll(entryScon, "next last = e.now", "next last = 0"), "step.ordered"},
	}
	for _, tc := range brokenCases {
		sys := mustLoad(t, tc.src)
		rep := core.CheckSMT(context.Background(), sys, z3Path)
		if rep.Status != core.SMTInductiveCounterexample {
			t.Fatalf("%s: CheckSMT got %s, want InductiveCounterexample", tc.name, rep.Status)
		}
		matched := false
		for _, r := range rep.Results {
			if r.Kind == "inductive" && r.SolverStatus == "sat" && r.ReplayedKey == tc.wantKey {
				matched = true
			}
		}
		if !matched {
			t.Fatalf("%s: expected replayed violation %q, got results %+v", tc.name, tc.wantKey, rep.Results)
		}
	}

	// 3. Unreachable-state counterexample to the converse of induction
	//    (MATHEMATICAL_FOUNDATION.md / Foundation.Control.unreachable_bad):
	//    BFS reachable check PASSES, while unstrengthened induction FAILS at n = 2.
	unreachableJump := `scon 0.1
system UnreachableJump {
  state n: Int[0..2] = 0
  feature tick() {
    next n = if pre.n == 2 then 3 else pre.n
    ensures bounded: post.n <= 2
  }
}
`
	ujSys := mustLoad(t, unreachableJump)
	if bfs := ujSys.Verify(core.DefaultVerifyLimits); bfs.Status != core.VerifyExhaustive || bfs.ReachableStates != 1 {
		t.Fatalf("UnreachableJump BFS: got %+v, want Exhaustive with 1 reachable state", bfs)
	}
	if smt := core.CheckSMT(context.Background(), ujSys, z3Path); smt.Status != core.SMTInductiveCounterexample {
		t.Fatalf("UnreachableJump SMT: got %+v, want InductiveCounterexample", smt)
	}
}

func TestEmitLeanObligationsAndMissingToolchain(t *testing.T) {
	for _, tc := range []struct {
		name         string
		src          string
		wantTheorems []string
	}{
		{"Counter", counterScon, []string{"init_fits", "fits_state_inc", "ensures_inc_grows"}},
		{"Transfer", transferScon, []string{"init_fits", "init_inv_total", "fits_state_move", "ensures_move_credit", "invariant_move_total"}},
		{"Entry", entryScon, []string{"init_fits", "frame_enter_last", "step_tick_ordered", "ensures_tick_locked"}},
		{"Price", priceScon, []string{"init_fits", "fits_result_quote", "ensures_quote_policy"}},
	} {
		sys := mustLoad(t, tc.src)
		plan, err := core.EmitLean(sys)
		if err != nil {
			t.Fatalf("%s: EmitLean failed: %v", tc.name, err)
		}
		if plan.Toolchain != core.LeanToolchain || plan.ContractIRHash != sys.ContractIRHash() {
			t.Fatalf("%s: bad metadata: %+v", tc.name, plan)
		}
		for _, ob := range plan.Obligations {
			if ob.Status != "Generated" {
				t.Errorf("%s: obligation %s status = %q, want Generated (never claim Proved without kernel check)", tc.name, ob.Name, ob.Status)
			}
		}
		for _, want := range tc.wantTheorems {
			if !strings.Contains(plan.LeanSource, "theorem "+want+" ") || !strings.Contains(plan.LeanSource, "#print axioms SCON."+want) {
				t.Errorf("%s: generated Lean missing theorem/axiom check for %q", tc.name, want)
			}
		}
		if strings.Contains(plan.LeanSource, "sorry") {
			t.Errorf("%s: generated Lean must never contain sorry", tc.name)
		}
	}

	// Explicitly verify missing lean executable reports Incomplete (never Checked).
	counter := mustLoad(t, counterScon)
	rep := core.CheckLean(context.Background(), counter, "/nonexistent/lean")
	if rep.Status != core.LeanIncomplete {
		t.Fatalf("missing lean binary: got %s, want Incomplete", rep.Status)
	}
}

const captureScon = `scon 0.1
system Capture {
  rule c() -> Int = 2
  rule r(rule_c: Int) -> Int = c()
  state n: Int[0..1] = 0
  feature tick() {
    next n = r(pre.n)
    ensures same: post.n == pre.n
  }
}`

const collisionScon = `scon 0.1
system Collision {
  record R { x: Bool }
  feature f(a: R, a__x: Bool) -> Bool {
    result = a.x == a__x
    ensures always: result
  }
}`

const falseScon = `scon 0.1
system FalseClaim {
 feature f() -> Bool {
   result = false
   ensures must: result
 }
}`

func TestNativeLeanLive(t *testing.T) {
	if _, err := exec.LookPath("lean"); err != nil && os.Getenv("SCON_REQUIRE_LEAN") != "1" {
		t.Skip("Lean unavailable")
	}
	forward := `scon 0.1
system Forward {
 record A { e: Z }
 enum Z { Yes, No }
 feature f(r: A) -> Z { result = r.e }
}`
	vacuous := strings.Replace(counterScon, "pre.n < 2", "pre.n > 2", 1)
	for _, tc := range []struct {
		source string
		want   core.LeanStatus
	}{
		{counterScon, core.LeanChecked}, {transferScon, core.LeanChecked},
		{riskScon, core.LeanChecked}, {accessScon, core.LeanChecked},
		{doorScon, core.LeanChecked}, {robotScon, core.LeanChecked},
		{entryScon, core.LeanChecked}, {priceScon, core.LeanChecked},
		{forward, core.LeanChecked}, {captureScon, core.LeanUnproved},
		{falseScon, core.LeanUnproved}, {vacuous, core.LeanIncomplete},
	} {
		sys := mustLoad(t, tc.source)
		t.Run(sys.Name+"/"+string(tc.want), func(t *testing.T) {
			rep := core.CheckLean(context.Background(), sys, "")
			if rep.Status != tc.want {
				t.Fatalf("got %s: %s\n%s", rep.Status, rep.Reason, rep.Diagnostic)
			}
			if tc.want == core.LeanUnproved && !strings.Contains(rep.Diagnostic, "unsolved goals") {
				t.Fatalf("expected a failed goal, got %s", rep.Diagnostic)
			}
			if tc.want == core.LeanIncomplete && !strings.Contains(rep.Reason, "admission") {
				t.Fatalf("expected missing admission: %+v", rep)
			}
		})
	}
}

func TestSMTReplayAndExport(t *testing.T) {
	if _, err := exec.LookPath("z3"); err != nil && os.Getenv("SCON_REQUIRE_Z3") != "1" {
		t.Skip("Z3 unavailable")
	}
	for _, tc := range []struct{ source, key string }{{captureScon, "range.n"}, {collisionScon, "ensures.always"}, {falseScon, "ensures.must"}} {
		sys := mustLoad(t, tc.source)
		bfs := sys.Verify(core.DefaultVerifyLimits)
		rep := core.CheckSMT(context.Background(), sys, "")
		if bfs.Status != core.VerifyViolates || rep.Status != core.SMTInductiveCounterexample || rep.Results[1].ReplayedKey != tc.key {
			t.Fatalf("%s: %+v %+v", sys.Name, bfs, rep)
		}
	}
	source := `scon 0.1
system Signed {
 enum E { Z, A }
 record R { x:Int[-5..5], k:E }
 feature f(a:R) -> R {
   result = R { x = div_floor(-2 * (a.x + 1), 3), k = a.k }
   ensures floor: 3 * result.x <= -2 * (a.x + 1) and -2 * (a.x + 1) < 3 * result.x + 3 and result.k == a.k
 }
}`
	for _, src := range []string{source, strings.Replace(source, "3 * result.x <=", "3 * result.x ==", 1)} {
		sys := mustLoad(t, src)
		rep := core.CheckSMT(context.Background(), sys, "")
		if src == source {
			if rep.Status != core.SMTSymbolicUnsat {
				t.Fatal(rep)
			}
		} else if rep.Status != core.SMTInductiveCounterexample || rep.Results[1].ReplayedKey != "ensures.floor" {
			t.Fatal(rep)
		}
	}
	file := filepath.Join(t.TempDir(), "counter.scon")
	if err := os.WriteFile(file, []byte(counterScon), 0600); err != nil {
		t.Fatal(err)
	}
	var script strings.Builder
	if err := core.RunCLI([]string{"emit-smt", file}, &script); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("z3", "-in")
	cmd.Stdin = strings.NewReader(script.String())
	if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "unsat\nunsat\nsat" {
		t.Fatalf("bad SMT script: %v %s", err, out)
	}
}
