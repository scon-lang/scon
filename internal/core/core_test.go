package core_test

import (
	"math/big"
	"strings"
	"testing"

	"github.com/scon-lang/scon/internal/core"
)

const (
	counterScon = `scon 0.1
system Counter {
  state n: Int[0..2] = 0

  feature inc() {
    requires room: pre.n < 2
    next n = pre.n + 1
    ensures grows: pre.n < post.n
  }
}
`
	transferScon = `scon 0.1
system Transfer {
  state a: Int[0..10] = 10
  state b: Int[0..10] = 0
  invariant total: a + b == 10
  feature move(m: Int[1..10]) {
    requires funds: m <= pre.a
    next a = pre.a - m
    next b = pre.b + m
    ensures credit: post.b - pre.b == m
  }
}
`
	riskScon = `scon 0.1
system Risk {
  rule fits(x: Int, y: Int) -> Bool = x + y <= 10
  feature approve(held: Int[0..10], lots: Int[1..10]) -> Bool {
    result = fits(held, lots)
    ensures cap: result => held + lots <= 10
  }
}
`
	accessScon = `scon 0.1
system Access {
  feature read(auth: Bool, owner: Bool) -> Bool {
    result = auth and owner
    ensures private: result => (auth and owner)
  }
}
`
	doorScon = `scon 0.1
system Door {
  state open: Bool = false
  feature enter() {
    requires closed: not pre.open
    next open = true
    ensures opened: post.open
  }
  feature close() {
    requires opened: pre.open
    next open = false
    ensures closed: not post.open
  }
}
`
	robotScon = `scon 0.1
system Robot {
  feature move(fresh: Bool, clear: Bool, request: Bool) -> Bool {
    assume sample: fresh
    result = request and clear
    ensures interlock: result => clear
  }
}
`
	routerScon = `scon 0.1
system Router {
  enum Route { East, West }
  relation feature choose(westReady: Bool) -> Route {
    ensures available: result == Route.West => westReady
  }
}
`
	entryScon = `scon 0.1
system Entry {
  enum Mode {
    Closed,
    Open,
    Locked
  }
  record Event {
    now: Int[0..99],
    unlock: Bool
  }
  state mode: Mode = Mode.Locked
  state last: Int[0..99] = 0
  step ordered: pre.last <= post.last
  feature tick(e: Event) {
    assume sample: pre.last <= e.now
    next last = e.now
    next mode = if e.unlock then Mode.Closed else pre.mode
    ensures locked: (post.mode == Mode.Locked) <=> (pre.mode == Mode.Locked and not e.unlock)
  }
  feature enter() {
    requires ready: pre.mode == Mode.Closed
    next mode = Mode.Open
    unchanged last
    ensures entered: post.mode == Mode.Open
  }
}
`
	schedulerScon = `scon 0.1
system Scheduler {
  state pending: Int[0..10] = 4
  state active: Bool = true
  step draining: post.pending <= pre.pending
  relation feature grant() -> Int[1..10] {
    requires work: pre.active and pre.pending > 0
    changes pending
    unchanged active
    ensures accounted: post.pending + result == pre.pending
  }
}
`
	priceScon = `scon 0.1
system Price {
  feature quote(cents: Int[0..1000000]) -> Int[0..1000000] {
    result = if cents < 10000 then cents else cents - div_floor(10 * cents, 100)
    ensures policy: result == (if cents < 10000 then cents else div_floor(9 * cents + 9, 10))
  }
}
`
)

func mustLoad(t *testing.T, src string) *core.System {
	t.Helper()
	sys, err := core.Load([]byte(src))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	return sys
}

func TestExpressionDigestsMatchPhase2(t *testing.T) {
	controls := []struct {
		src    string
		ir     string
		digest string
	}{
		{"-3", "(int -3)", "7eb93a8f4174fb3300a90d2a2d45c0f2f108e48a291d39e2365825c42e88d916"},
		{"x * 2", "(mul_const 2 (param x))", "20a964d3972bd8628e8d3ce8ac0fbd246acdf445d6f1d091bc8b21c51e65c401"},
		{"2 * x", "(mul_const 2 (param x))", "20a964d3972bd8628e8d3ce8ac0fbd246acdf445d6f1d091bc8b21c51e65c401"},
		{"a - b", "(sub (param a) (param b))", "2b06e8a851af4c812bf86e1efcbf835d061282926c511dd5becd5b9c77d40fe3"},
		{"b - a", "(sub (param b) (param a))", "3387cf73f0dda44261741a8c17bb1ac3aaf053a3b796c643e17e4fdb6db554cc"},
		{"Route.East", "(enum_value Route East)", "e037c08ae9a054b17c555080cf1d88f93a76301dfbf3149a90dc02f1811fc3ea"},
		{"false", "(bool false)", "11a76753b42f1d7bff03d09f8ebe7a0283d7587a339f6ce6e301b33725397e15"},
		{"a != b", "(not (eq (param a) (param b)))", "45d3cea2b13b88d699a51010a2a98807941b762ea5c4e9c1c70dbbb8f080fc66"},
		{"a > b", "(not (le (param a) (param b)))", "856e3d416d558e509d946efef9f2cc541951253cef29332bb20e5acdf8c7f0e5"},
		{"a >= b", "(not (lt (param a) (param b)))", "d99b6f091af632ba316dcf7cf33091ffb1a6267110d228a989ccf9b8454316d7"},
		{"p => q", "(if (param p) (param q) (bool true))", "0ca10ab01ff373b21051b85867b97d55277ef8a13cc34476f5fede299bf045e1"},
		{"p <=> q", "(eq (param p) (param q))", "aa77c0c1ef95235f5e95805d74f34dfe283281cc080290b4c0397b8d67cc9193"},
		{"2 * 3", "(mul_const 2 (int 3))", "93fcfbfb6139bc13f7031eedf47adcf69a81278e733261f45df713733b21bfe6"},
		{"div_floor(a, 100)", "(div_floor (param a) 100)", "cf5dbb0c08df3c55752b9172e82c18da4021d370de8b67136ff8d3a39dcb8d57"},
		{"Order { lots = n, live = true }", "(construct Order (entries (entry live (bool true)) (entry lots (param n))))", "6431eaae3d8e7765f45dc7ccfbfca936ede8bf39674005523e7ebbbad8ac8e43"},
		{"Order {\n  live = true,\n  lots = n\n}", "(construct Order (entries (entry live (bool true)) (entry lots (param n))))", "6431eaae3d8e7765f45dc7ccfbfca936ede8bf39674005523e7ebbbad8ac8e43"},
		{"a - -3", "(sub (param a) (int -3))", "e5d6da3960a66ed8f4fef5d48585870b279eaca5c2df0611120268fe58898d26"},
		{"a -1", "(sub (param a) (int 1))", "b91f53843fbd8fa47234faf59771da89ac0f4ba389c0f92d329c1d589edf3ae3"},
	}

	for _, tc := range controls {
		wrapper := "scon 0.1\nsystem ExprWrap {\n" +
			"  enum Route { East, West }\n" +
			"  record Order { lots: Int[1..10], live: Bool }\n" +
			"  feature f(a: Int[0..10], b: Int[0..10], x: Int[0..10], p: Bool, q: Bool, n: Int[1..10]) -> Bool {\n" +
			"    result = (" + tc.src + ") == (" + tc.src + ")\n" +
			"  }\n}\n"
		sys := mustLoad(t, wrapper)
		eqExpr, ok := sys.Features[0].Output.(*core.BinaryExpr)
		if !ok {
			t.Fatalf("%q: expected BinaryExpr output", tc.src)
		}
		gotIR := eqExpr.Left.CanonicalBytes()
		if gotIR != tc.ir {
			t.Fatalf("%q: got IR %q, want %q", tc.src, gotIR, tc.ir)
		}
		gotDigest := core.DigestBytes(core.DomainTagExpr, gotIR)
		if gotDigest != tc.digest {
			t.Fatalf("%q: got digest %s, want %s", tc.src, gotDigest, tc.digest)
		}
	}
}

func TestFullSystemDigestsMatchPhase2(t *testing.T) {
	cases := []struct {
		name   string
		src    string
		digest string
	}{
		{"Counter", counterScon, "ffc64a4011caac56a1d7b50aa27b3addc6a5356af0f9769ab4072a726e416b45"},
		{"Router", routerScon, "9024d89579035d6d655ee3796fa75a51e60be2dca5684f0b0e92f61d79a161de"},
		{"Entry", entryScon, "fda6eeb71ec25c40aed6161f55f8c3d19b60ea24d6c758efd5d20bf8fafe93d7"},
		{"Scheduler", schedulerScon, "d9853193e54d26a6fb3077d277af763d0ed4655d3fd2708939f21acff6f5d488"},
		{"Price", priceScon, "9267d4b57d727c0654d67ae7888eb2692db503b6d17ecb41a95f0ce927bb244f"},
	}

	for _, tc := range cases {
		sys := mustLoad(t, tc.src)
		if got := sys.ContractIRHash(); got != tc.digest {
			t.Fatalf("%s: got hash %s, want %s\nIR: %s", tc.name, got, tc.digest, sys.CanonicalBytes())
		}
	}
}

func TestCanonicalInvarianceAndSensitivity(t *testing.T) {
	orig := mustLoad(t, counterScon)
	reformatted := "// comment\r\nscon 0.1\r\nsystem Counter {\r\n" +
		"  feature inc() {\r\n" +
		"    ensures grows: (pre.n < post.n)\r\n" +
		"    next n = (pre.n + 1)\r\n" +
		"    requires room: pre.n < 2\r\n" +
		"  }\r\n" +
		"  state n: Int[0..2] = 0\r\n}\r\n"
	if mustLoad(t, reformatted).ContractIRHash() != orig.ContractIRHash() {
		t.Fatal("reformatted Counter changed ContractIRHash")
	}

	relabeled := mustLoad(t, strings.ReplaceAll(counterScon, "ensures grows:", "ensures increases:"))
	if relabeled.ContractIRHash() == orig.ContractIRHash() {
		t.Fatal("relabeled clause produced identical ContractIRHash")
	}

	entryOrig := mustLoad(t, entryScon)
	entryExplicit := mustLoad(t, strings.ReplaceAll(entryScon, "unchanged last", "next last = pre.last"))
	if entryOrig.ContractIRHash() == entryExplicit.ContractIRHash() {
		t.Fatal("unchanged vs explicit next copy produced identical ContractIRHash")
	}
}

func TestNegativeControlsRejected(t *testing.T) {
	rejects := []struct {
		name string
		raw  []byte
	}{
		{"unsupported_version", []byte(strings.ReplaceAll(counterScon, "scon 0.1", "scon 0.2"))},
		{"legacy_json", []byte(`{"specification": "scon/draft-1"}`)},
		{"empty_file", []byte("")},
		{"utf8_bom", append([]byte{0xEF, 0xBB, 0xBF}, []byte(counterScon)...)},
		{"nul_byte", []byte("scon 0.1\x00\nsystem Z { feature f() -> Bool { result = true } }\n")},
		{"lone_cr", []byte(strings.ReplaceAll(counterScon, "\n", "\r"))},
		{"moved_clause", []byte("scon 0.1\nsystem Counter {\n  state n: Int[0..2] = 0\n  feature inc() {\n    requires room: pre.n < 2\n    next n = pre.n + 1\n  }\n  ensures grows: pre.n < post.n\n}\n")},
		{"missing_frame", []byte("scon 0.1\nsystem Counter {\n  state n: Int[0..2] = 0\n  feature inc() {\n    requires room: pre.n < 2\n    ensures grows: pre.n < post.n\n  }\n}\n")},
		{"duplicate_frame", []byte("scon 0.1\nsystem Counter {\n  state n: Int[0..2] = 0\n  feature inc() {\n    next n = pre.n + 1\n    unchanged n\n    ensures grows: pre.n < post.n\n  }\n}\n")},
		{"model_missing_result", []byte("scon 0.1\nsystem Router {\n  enum Route { East, West }\n  feature choose(westReady: Bool) -> Route {\n    ensures available: result == Route.West => westReady\n  }\n}\n")},
		{"post_in_requires", []byte("scon 0.1\nsystem Counter {\n  state n: Int[0..2] = 0\n  feature inc() {\n    requires room: post.n < 2\n    next n = pre.n + 1\n  }\n}\n")},
		{"negative_zero", []byte("scon 0.1\nsystem Z {\n  feature f() -> Int[0..1] {\n    result = -0\n  }\n}\n")},
		{"leading_zero", []byte("scon 0.1\nsystem Z {\n  feature f() -> Int[0..1] {\n    result = 01\n  }\n}\n")},
		{"unary_minus", []byte("scon 0.1\nsystem Z {\n  feature f(x: Int[0..1]) -> Int[-1..1] {\n    result = -x\n  }\n}\n")},
		{"chained_cmp", []byte("scon 0.1\nsystem Z {\n  feature f(x: Int[0..2]) -> Bool {\n    result = 0 < x < 2\n  }\n}\n")},
		{"chained_mul", []byte("scon 0.1\nsystem Z {\n  feature f(x: Int[0..2]) -> Int[0..12] {\n    result = 2 * 3 * x\n  }\n}\n")},
		{"nested_mul", []byte("scon 0.1\nsystem Z {\n  feature f(x: Int[0..2]) -> Int[0..12] {\n    result = 2 * (3 * x)\n  }\n}\n")},
		{"var_var_mul", []byte("scon 0.1\nsystem Z {\n  feature f(x: Int[0..2], y: Int[0..2]) -> Int[0..4] {\n    result = x * y\n  }\n}\n")},
		{"div_floor_zero", []byte("scon 0.1\nsystem Z {\n  feature f(x: Int[0..2]) -> Int[0..2] {\n    result = div_floor(x, 0)\n  }\n}\n")},
		{"reserved_field_name", []byte("scon 0.1\nsystem Z {\n  state step: Int[0..1] = 0\n  feature f() {\n    unchanged step\n  }\n}\n")},
		{"dup_record_entry", []byte("scon 0.1\nsystem Z {\n  record R { a: Bool }\n  feature f() -> R {\n    result = R { a = true, a = false }\n  }\n}\n")},
		{"rule_cycle", []byte("scon 0.1\nsystem Z {\n  rule r1(x: Int) -> Int = if false then r2(x) else 0\n  rule r2(x: Int) -> Int = if false then r1(x) else 0\n  feature f(x: Int[0..1]) -> Int[0..1] {\n    result = r1(x)\n  }\n}\n")},
		{"relation_no_ensures", []byte("scon 0.1\nsystem Z {\n  relation feature f() -> Bool {\n    requires ok: true\n  }\n}\n")},
		{"inverted_interval", []byte("scon 0.1\nsystem Z {\n  feature f(x: Int[2..1]) -> Bool {\n    result = true\n  }\n}\n")},
		{"nested_record", []byte("scon 0.1\nsystem Z {\n  record Inner { a: Bool }\n  record Outer { i: Inner }\n  feature f() -> Bool {\n    result = true\n  }\n}\n")},
		{"cross_enum_eq", []byte("scon 0.1\nsystem Z {\n  enum A { X }\n  enum B { X }\n  feature f() -> Bool {\n    result = A.X == B.X\n  }\n}\n")},
	}

	for _, tc := range rejects {
		if _, err := core.Load(tc.raw); err == nil {
			t.Errorf("negative control %q was unexpectedly accepted", tc.name)
		}
	}
}

func TestPhase1Explorations(t *testing.T) {
	cases := []struct {
		name      string
		src       string
		reachable int
		visited   int
		admitted  int
		excluded  int
	}{
		{"Counter", counterScon, 3, 3, 2, 1},
		{"Transfer", transferScon, 11, 110, 55, 55},
		{"Risk", riskScon, 1, 110, 110, 0},
		{"Access", accessScon, 1, 4, 4, 0},
		{"Door", doorScon, 2, 4, 2, 2},
		{"Robot", robotScon, 1, 8, 4, 4},
	}

	for _, tc := range cases {
		sys := mustLoad(t, tc.src)
		rep := sys.Verify(core.DefaultVerifyLimits)
		if rep.Status != core.VerifyExhaustive {
			t.Fatalf("%s: got status %s (%s), want Exhaustive", tc.name, rep.Status, rep.Reason)
		}
		if rep.ReachableStates != tc.reachable || rep.RequestsVisited != tc.visited ||
			rep.Admitted != tc.admitted || rep.Excluded != tc.excluded {
			t.Fatalf("%s: got [%d %d %d %d], want [%d %d %d %d]",
				tc.name, rep.ReachableStates, rep.RequestsVisited, rep.Admitted, rep.Excluded,
				tc.reachable, tc.visited, tc.admitted, tc.excluded)
		}
	}
}

func TestPhase1ModelStepsAndMutations(t *testing.T) {
	// Counter + unguarded mutation
	counter := mustLoad(t, counterScon)
	if out := counter.Step("inc", core.State{"n": core.IntValue(0)}, nil); out.Status != core.StatusOK || !out.Successor["n"].Equal(core.IntValue(1)) {
		t.Fatalf("Counter.inc(0): %+v", out)
	}
	if out := counter.Step("inc", core.State{"n": core.IntValue(2)}, nil); out.Status != core.StatusExcluded || out.FailureKey() != "requires.room" {
		t.Fatalf("Counter.inc(2): %+v", out)
	}
	unguarded := mustLoad(t, strings.ReplaceAll(counterScon, "    requires room: pre.n < 2\n", ""))
	if out := unguarded.Step("inc", core.State{"n": core.IntValue(2)}, nil); out.Status != core.StatusViolates || out.FailureKey() != "range.n" {
		t.Fatalf("Counter.unguarded(2): %+v", out)
	}
	if rep := unguarded.Verify(core.DefaultVerifyLimits); rep.Status != core.VerifyViolates || rep.FailurePhase != "range" || rep.FailureTarget != "n" || len(rep.Counterexample) != 3 {
		t.Fatalf("Counter.unguarded Verify: %+v", rep)
	}

	// Transfer + OutOfDomain + shortCredit mutation
	transfer := mustLoad(t, transferScon)
	if out := transfer.Step("move", core.State{"a": core.IntValue(10), "b": core.IntValue(0)}, map[string]core.Value{"m": core.IntValue(10)}); out.Status != core.StatusOK || !out.Successor["a"].Equal(core.IntValue(0)) || !out.Successor["b"].Equal(core.IntValue(10)) {
		t.Fatalf("Transfer.move(10): %+v", out)
	}
	if out := transfer.Step("move", core.State{"a": core.IntValue(10), "b": core.IntValue(0)}, map[string]core.Value{"m": core.IntValue(0)}); out.Status != core.StatusOutOfDomain || out.Target != "m" {
		t.Fatalf("Transfer.move(0): %+v", out)
	}
	shortCredit := mustLoad(t, strings.ReplaceAll(transferScon, "next b = pre.b + m", "next b = pre.b + m - 1"))
	if out := shortCredit.Step("move", core.State{"a": core.IntValue(10), "b": core.IntValue(0)}, map[string]core.Value{"m": core.IntValue(1)}); out.Status != core.StatusViolates || out.FailureKey() != "ensures.credit" {
		t.Fatalf("Transfer.shortCredit: %+v", out)
	}

	// Risk + cap11 mutation
	risk := mustLoad(t, riskScon)
	if out := risk.Step("approve", nil, map[string]core.Value{"held": core.IntValue(8), "lots": core.IntValue(2)}); out.Status != core.StatusOK || !out.Result.Bool {
		t.Fatalf("Risk(8,2): %+v", out)
	}
	if out := risk.Step("approve", nil, map[string]core.Value{"held": core.IntValue(8), "lots": core.IntValue(3)}); out.Status != core.StatusOK || out.Result.Bool {
		t.Fatalf("Risk(8,3): %+v", out)
	}
	riskCap11 := mustLoad(t, strings.ReplaceAll(riskScon, "x + y <= 10", "x + y <= 11"))
	if out := riskCap11.Step("approve", nil, map[string]core.Value{"held": core.IntValue(1), "lots": core.IntValue(10)}); out.Status != core.StatusViolates || out.FailureKey() != "ensures.cap" {
		t.Fatalf("Risk.cap11: %+v", out)
	}

	// Access + either mutation
	accessEither := mustLoad(t, strings.ReplaceAll(accessScon, "result = auth and owner", "result = auth or owner"))
	if out := accessEither.Step("read", nil, map[string]core.Value{"auth": core.BoolValue(false), "owner": core.BoolValue(true)}); out.Status != core.StatusViolates || out.FailureKey() != "ensures.private" {
		t.Fatalf("Access.either: %+v", out)
	}

	// Robot + ignoreClear mutation
	robot := mustLoad(t, robotScon)
	if out := robot.Step("move", nil, map[string]core.Value{"fresh": core.BoolValue(false), "clear": core.BoolValue(true), "request": core.BoolValue(true)}); out.Status != core.StatusExcluded || out.FailureKey() != "assume.sample" {
		t.Fatalf("Robot stale: %+v", out)
	}
	robotBad := mustLoad(t, strings.ReplaceAll(robotScon, "result = request and clear", "result = request"))
	if out := robotBad.Step("move", nil, map[string]core.Value{"fresh": core.BoolValue(true), "clear": core.BoolValue(false), "request": core.BoolValue(true)}); out.Status != core.StatusViolates || out.FailureKey() != "ensures.interlock" {
		t.Fatalf("Robot.ignoreClear: %+v", out)
	}

	// Entry + rewind mutation (step invariant failure)
	entry := mustLoad(t, entryScon)
	ev := core.RecordValue("Event", map[string]core.Value{"now": core.IntValue(4), "unlock": core.BoolValue(true)})
	out := entry.Step("tick", core.State{"mode": core.EnumValue("Mode", "Locked"), "last": core.IntValue(0)}, map[string]core.Value{"e": ev})
	if out.Status != core.StatusOK || !out.Successor["mode"].Equal(core.EnumValue("Mode", "Closed")) || !out.Successor["last"].Equal(core.IntValue(4)) {
		t.Fatalf("Entry.tick(4,true): %+v", out)
	}
	evStale := core.RecordValue("Event", map[string]core.Value{"now": core.IntValue(3), "unlock": core.BoolValue(false)})
	out = entry.Step("tick", core.State{"mode": core.EnumValue("Mode", "Open"), "last": core.IntValue(4)}, map[string]core.Value{"e": evStale})
	if out.Status != core.StatusExcluded || out.FailureKey() != "assume.sample" {
		t.Fatalf("Entry.tick stale: %+v", out)
	}
	entryRewind := mustLoad(t, strings.ReplaceAll(entryScon, "next last = e.now", "next last = 0"))
	ev4 := core.RecordValue("Event", map[string]core.Value{"now": core.IntValue(4), "unlock": core.BoolValue(false)})
	out = entryRewind.Step("tick", core.State{"mode": core.EnumValue("Mode", "Open"), "last": core.IntValue(4)}, map[string]core.Value{"e": ev4})
	if out.Status != core.StatusViolates || out.FailureKey() != "step.ordered" {
		t.Fatalf("Entry.rewind: %+v", out)
	}
}

func TestPhase1ObservationsAndRelations(t *testing.T) {
	sched := mustLoad(t, schedulerScon)
	st := core.State{"pending": core.IntValue(4), "active": core.BoolValue(true)}

	// Executing a relation directly without observation must return Unsupported.
	if out := sched.Step("grant", st, nil); out.Status != core.StatusUnsupported {
		t.Fatalf("Step on relation: got %+v, want Unsupported", out)
	}
	if rep := sched.Verify(core.DefaultVerifyLimits); rep.Status != core.VerifyUnsupported {
		t.Fatalf("Verify on relation: got %+v, want Unsupported", rep)
	}

	val := func(v core.Value) *core.Value { return &v }
	obsCases := []struct {
		name string
		obs  core.Observation
		want core.StepStatus
		key  string
	}{
		{"grant_1_conforms", core.Observation{Result: val(core.IntValue(1)), Post: core.State{"pending": core.IntValue(3), "active": core.BoolValue(true)}}, core.StatusConforms, ""},
		{"grant_4_conforms", core.Observation{Result: val(core.IntValue(4)), Post: core.State{"pending": core.IntValue(0), "active": core.BoolValue(true)}}, core.StatusConforms, ""},
		{"bad_accounted", core.Observation{Result: val(core.IntValue(1)), Post: core.State{"pending": core.IntValue(2), "active": core.BoolValue(true)}}, core.StatusViolates, "ensures.accounted"},
		{"frame_before_ensures", core.Observation{Result: val(core.IntValue(1)), Post: core.State{"pending": core.IntValue(2), "active": core.BoolValue(false)}}, core.StatusViolates, "frame.active"},
		{"range_before_frame", core.Observation{Result: val(core.IntValue(0)), Post: core.State{"pending": core.IntValue(4), "active": core.BoolValue(false)}}, core.StatusViolates, "range.result"},
	}
	for _, tc := range obsCases {
		out := sched.Observe("grant", st, nil, tc.obs)
		if out.Status != tc.want || out.FailureKey() != tc.key {
			t.Fatalf("%s: got (%s, %q), want (%s, %q)", tc.name, out.Status, out.FailureKey(), tc.want, tc.key)
		}
	}

	router := mustLoad(t, routerScon)
	east := core.EnumValue("Route", "East")
	west := core.EnumValue("Route", "West")
	if out := router.Observe("choose", nil, map[string]core.Value{"westReady": core.BoolValue(false)}, core.Observation{Result: &east, Post: core.State{}}); out.Status != core.StatusConforms {
		t.Fatalf("Router East: %+v", out)
	}
	if out := router.Observe("choose", nil, map[string]core.Value{"westReady": core.BoolValue(false)}, core.Observation{Result: &west, Post: core.State{}}); out.Status != core.StatusViolates || out.FailureKey() != "ensures.available" {
		t.Fatalf("Router West blocked: %+v", out)
	}
	if out := router.Observe("choose", nil, map[string]core.Value{"westReady": core.BoolValue(true)}, core.Observation{Result: nil, Post: core.State{}}); out.Status != core.StatusIncomplete {
		t.Fatalf("Router missing result: %+v", out)
	}
	if out := router.Observe("choose", nil, map[string]core.Value{"westReady": core.BoolValue(true)}, core.Observation{Result: &east, Post: nil}); out.Status != core.StatusIncomplete {
		t.Fatalf("Router missing post: %+v", out)
	}
}

func TestFloorDivisionAndBigIntArithmetic(t *testing.T) {
	src := `scon 0.1
system Math {
  feature f(a: Int[-10..10]) -> Int[-10..10] {
    result = div_floor(a, 2)
  }
}
`
	sys := mustLoad(t, src)
	for _, tc := range []struct{ in, want int64 }{
		{-3, -2}, {-4, -2}, {0, 0}, {3, 1},
	} {
		out := sys.Step("f", nil, map[string]core.Value{"a": core.IntValue(tc.in)})
		if out.Status != core.StatusOK || !out.Result.Equal(core.IntValue(tc.want)) {
			t.Fatalf("div_floor(%d, 2): got %+v, want %d", tc.in, out, tc.want)
		}
	}

	// Price boundaries: 9999 -> 9999, 10000 -> 9000, 10001 -> 9001
	price := mustLoad(t, priceScon)
	for _, tc := range []struct{ in, want int64 }{
		{9999, 9999}, {10000, 9000}, {10001, 9001},
	} {
		out := price.Step("quote", nil, map[string]core.Value{"cents": core.IntValue(tc.in)})
		if out.Status != core.StatusOK || !out.Result.Equal(core.IntValue(tc.want)) {
			t.Fatalf("Price.quote(%d): got %+v, want %d", tc.in, out, tc.want)
		}
	}

	// Exact arithmetic beyond int64 (2^100 + 1)
	huge := "1267650600228229401496703205376"
	hugePlusOne := "1267650600228229401496703205377"
	bigSrc := "scon 0.1\nsystem Huge {\n  feature bump(x: Int[0.." + huge + "]) -> Int[0.." + hugePlusOne + "] {\n    result = x + 1\n    ensures gt: result > x\n  }\n}\n"
	bigSys := mustLoad(t, bigSrc)
	hVal, _ := new(big.Int).SetString(huge, 10)
	wantVal, _ := new(big.Int).SetString(hugePlusOne, 10)
	out := bigSys.Step("bump", nil, map[string]core.Value{"x": core.BigIntValue(hVal)})
	if out.Status != core.StatusOK || !out.Result.Equal(core.BigIntValue(wantVal)) {
		t.Fatalf("Huge.bump: got %+v, want %s", out, hugePlusOne)
	}
}

func TestVerificationLimitsAndNonVacuity(t *testing.T) {
	transfer := mustLoad(t, transferScon)
	if rep := transfer.Verify(core.VerifyLimits{MaxStates: 3, MaxRequests: 100}); rep.Status != core.VerifyIncomplete {
		t.Fatalf("tight state limit: got %+v, want Incomplete", rep)
	}

	vacuous := mustLoad(t, `scon 0.1
system Vacuous {
  state n: Int[0..2] = 0
  feature neverRuns() {
    requires impossible: false
    next n = pre.n + 1
  }
}`)
	rep := vacuous.Verify(core.DefaultVerifyLimits)
	if rep.Status != core.VerifyIncomplete || len(rep.UncoveredFeatures) != 1 || rep.UncoveredFeatures[0] != "neverRuns" {
		t.Fatalf("vacuous feature: got %+v, want Incomplete with uncovered neverRuns", rep)
	}
}

func TestDeepCounterexampleReplay(t *testing.T) {
	// An increment of two is the shortest path. Check the input snapshots
	// survive enumeration and the terminal failure is the final step.
	sys := mustLoad(t, `scon 0.1
system Deep {
 state n: Int[0..4096] = 0
 feature inc(by: Int[1..2]) {
   requires room: pre.n + by <= 4096
   next n = pre.n + by
 }
 feature overflow() {
   requires full: pre.n == 4096
   next n = pre.n + 1
 }
}`)
	rep := sys.Verify(core.DefaultVerifyLimits)
	if rep.Status != core.VerifyViolates || len(rep.Counterexample) != 2049 {
		t.Fatalf("got %s, %d steps", rep.Status, len(rep.Counterexample))
	}
	state := sys.Init().State
	for i, step := range rep.Counterexample {
		out := sys.Step(step.Feature, state, step.Inputs)
		if i == 2048 {
			if out.Status != core.StatusViolates || out.FailureKey() != "range.n" {
				t.Fatalf("terminal step: %+v", out)
			}
		} else if out.Status != core.StatusOK || !step.Inputs["by"].Equal(core.IntValue(2)) {
			t.Fatalf("step %d: %+v", i, out)
		}
		state = out.Successor
	}
}
