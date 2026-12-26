package core_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/scon-lang/scon/internal/core"
)

func intPtr(n int) *int { return &n }

// TestPhase1TraceVectors verifies every single trace conformance case from
// conformance/foundation/vectors.json using the zero-JSON native trace parser
// and ReplayTrace engine.
func TestPhase1TraceVectors(t *testing.T) {
	transfer := mustLoad(t, transferScon)

	cases := []struct {
		name       string
		traceText  string
		verdict    core.ReceiptVerdict
		failKey    string
		conforming int
		excluded   []int
		breakIdx   *int
	}{
		{
			name: "clean exclusion between admitted transfers",
			traceText: `scon-trace 0.1
binding exact-transfer
0 | a=10,b=0 | move | m=6 | Ok() | a=4,b=6
1 | a=4,b=6  | move | m=5 | Excluded:requires.funds | a=4,b=6
2 | a=4,b=6  | move | m=4 | Ok() | a=0,b=10
`,
			verdict:    core.VerdictConforms,
			conforming: 2,
			excluded:   []int{1},
			breakIdx:   nil,
		},
		{
			name: "all excluded",
			traceText: `scon-trace 0.1
binding exact-transfer
0 | a=4,b=6 | move | m=5 | Excluded:requires.funds | a=4,b=6
`,
			verdict:    core.VerdictExcluded,
			failKey:    "requires.funds",
			conforming: 0,
			excluded:   []int{0},
			breakIdx:   nil,
		},
		{
			name: "mutation on exclusion",
			traceText: `scon-trace 0.1
binding exact-transfer
0 | a=4,b=6 | move | m=5 | Excluded:requires.funds | a=3,b=7
`,
			verdict:    core.VerdictViolates,
			failKey:    "binding.stasis",
			conforming: 0,
			excluded:   []int{0},
			breakIdx:   intPtr(0),
		},
		{
			name: "incorrect rejection label",
			traceText: `scon-trace 0.1
binding exact-transfer
0 | a=4,b=6 | move | m=5 | Excluded:requires.other | a=4,b=6
`,
			verdict:    core.VerdictViolates,
			failKey:    "binding.response",
			conforming: 0,
			excluded:   []int{0},
			breakIdx:   intPtr(0),
		},
		{
			name: "no inferred rollback",
			traceText: `scon-trace 0.1
binding exact-transfer
0 | a=4,b=6 | move | m=5 | Excluded:requires.funds | ?
1 | a=4,b=6 | move | m=4 | Ok() | a=0,b=10
`,
			verdict:    core.VerdictIncomplete,
			conforming: 0,
			excluded:   []int{0},
			breakIdx:   intPtr(0),
		},
		{
			name: "missing event",
			traceText: `scon-trace 0.1
binding exact-transfer
0 | a=10,b=0 | move | m=6 | Ok() | a=4,b=6
2 | a=4,b=6  | move | m=4 | Ok() | a=0,b=10
`,
			verdict:    core.VerdictIncomplete,
			conforming: 1,
			excluded:   nil,
			breakIdx:   intPtr(1),
		},
		{
			name: "first discrepancy survives missing suffix",
			traceText: `scon-trace 0.1
binding exact-transfer
0 | a=10,b=0 | move | m=6 | Ok() | a=5,b=5
1 | a=5,b=5  | move | m=4 | Ok() | ?
`,
			verdict:    core.VerdictViolates,
			failKey:    "model.a",
			conforming: 0,
			excluded:   nil,
			breakIdx:   intPtr(0),
		},
		{
			name: "unreported intervening change",
			traceText: `scon-trace 0.1
binding exact-transfer
0 | a=10,b=0 | move | m=6 | Ok() | a=4,b=6
1 | a=3,b=7  | move | m=3 | Ok() | a=0,b=10
`,
			verdict:    core.VerdictViolates,
			failKey:    "binding.continuity",
			conforming: 1,
			excluded:   nil,
			breakIdx:   intPtr(1),
		},
		{
			name: "empty trace",
			traceText: `scon-trace 0.1
binding exact-transfer
`,
			verdict:    core.VerdictIncomplete,
			conforming: 0,
			excluded:   nil,
			breakIdx:   intPtr(0),
		},
	}

	for _, tc := range cases {
		tr, err := transfer.ParseTrace([]byte(tc.traceText))
		if err != nil {
			t.Fatalf("%s: ParseTrace failed: %v", tc.name, err)
		}
		rcpt := transfer.ReplayTrace(tr)
		if !rcpt.VerifyID() {
			t.Fatalf("%s: receipt VerifyID failed", tc.name)
		}
		if rcpt.Body.Verdict != tc.verdict || rcpt.Body.FailureKey != tc.failKey ||
			rcpt.Body.ConformingCount != tc.conforming ||
			!slices.Equal(rcpt.Body.ExcludedIndices, tc.excluded) {
			t.Fatalf("%s: got (verdict=%s fail=%q conf=%d excl=%v), want (verdict=%s fail=%q conf=%d excl=%v)",
				tc.name, rcpt.Body.Verdict, rcpt.Body.FailureKey, rcpt.Body.ConformingCount, rcpt.Body.ExcludedIndices,
				tc.verdict, tc.failKey, tc.conforming, tc.excluded)
		}
		if (rcpt.Body.BreakIndex == nil) != (tc.breakIdx == nil) ||
			(rcpt.Body.BreakIndex != nil && *rcpt.Body.BreakIndex != *tc.breakIdx) {
			t.Fatalf("%s: break index mismatch: got %v, want %v", tc.name, rcpt.Body.BreakIndex, tc.breakIdx)
		}
	}
}

func TestBehavioralRelationAndRecordTraces(t *testing.T) {
	// Stateful behavioral relation (Scheduler): multiple valid grants conform.
	sched := mustLoad(t, schedulerScon)
	okTrace, err := sched.ParseTrace([]byte(`scon-trace 0.1
binding scheduler-live
0 | pending=4,active=true | grant | - | Ok(1) | pending=3,active=true
1 | pending=3,active=true | grant | - | Ok(3) | pending=0,active=true
2 | pending=0,active=true | grant | - | Excluded:requires.work | pending=0,active=true
`))
	if err != nil {
		t.Fatalf("Scheduler ParseTrace failed: %v", err)
	}
	rcpt := sched.ReplayTrace(okTrace)
	if rcpt.Body.Verdict != core.VerdictConforms || rcpt.Body.ConformingCount != 2 || !slices.Equal(rcpt.Body.ExcludedIndices, []int{2}) {
		t.Fatalf("Scheduler valid trace: %+v", rcpt.Body)
	}

	// Explicit provider failure on admitted request -> Violates:provider.failed.
	failTrace, err := sched.ParseTrace([]byte(`scon-trace 0.1
binding scheduler-live
0 | pending=4,active=true | grant | - | Failed | pending=4,active=true
`))
	if err != nil {
		t.Fatal(err)
	}
	if r := sched.ReplayTrace(failTrace); r.Body.Verdict != core.VerdictViolates || r.Body.FailureKey != "provider.failed" {
		t.Fatalf("Scheduler explicit failure: %+v", r.Body)
	}

	// Stateless behavioral relation (Router) with enum values.
	router := mustLoad(t, routerScon)
	rTrace, err := router.ParseTrace([]byte(`scon-trace 0.1
binding router-live
0 | - | choose | westReady=false | Ok(Route.East) | -
1 | - | choose | westReady=true  | Ok(Route.West) | -
`))
	if err != nil {
		t.Fatalf("Router ParseTrace failed: %v", err)
	}
	if r := router.ReplayTrace(rTrace); r.Body.Verdict != core.VerdictConforms || r.Body.ConformingCount != 2 {
		t.Fatalf("Router valid trace: %+v", r.Body)
	}

	// Record + Enum + Step invariant trace (Entry).
	entry := mustLoad(t, entryScon)
	eTrace, err := entry.ParseTrace([]byte(`scon-trace 0.1
binding entry-live
0 | mode=Mode.Locked,last=0 | tick  | e=Event{now=4,unlock=true} | Ok() | mode=Mode.Closed,last=4
1 | mode=Mode.Closed,last=4 | enter | -                          | Ok() | mode=Mode.Open,last=4
2 | mode=Mode.Open,last=4   | tick  | e=Event{now=3,unlock=false}| Excluded:assume.sample | mode=Mode.Open,last=4
`))
	if err != nil {
		t.Fatalf("Entry ParseTrace failed: %v", err)
	}
	if r := entry.ReplayTrace(eTrace); r.Body.Verdict != core.VerdictConforms || r.Body.ConformingCount != 2 || !slices.Equal(r.Body.ExcludedIndices, []int{2}) {
		t.Fatalf("Entry valid trace: %+v", r.Body)
	}
}

func TestReceiptIDIntegrityAndTamperDetection(t *testing.T) {
	transfer := mustLoad(t, transferScon)
	tr, err := transfer.ParseTrace([]byte(`scon-trace 0.1
binding exact-transfer
0 | a=10,b=0 | move | m=6 | Ok() | a=4,b=6
`))
	if err != nil {
		t.Fatal(err)
	}
	r1 := transfer.ReplayTrace(tr)
	r2 := transfer.ReplayTrace(tr)
	if r1.ReceiptID != r2.ReceiptID || !r1.VerifyID() {
		t.Fatalf("ReceiptID not deterministic or failed VerifyID")
	}

	// Tampering with verdict or count must invalidate VerifyID.
	tampered := r1
	tampered.Body.ConformingCount = 99
	if tampered.VerifyID() {
		t.Fatal("tampered receipt unexpectedly passed VerifyID")
	}
}

func TestReplayIdentityAndShape(t *testing.T) {
	sys := mustLoad(t, counterScon)
	header := "scon-trace 0.1\n"
	binding := "binding counter\n"
	step := "0 | n=0 | inc | - | Ok() | n=1\n"
	for _, bad := range []string{
		step, binding + binding + step, binding + step + "binding other", "binding other incorrect\n" + step,
		binding + strings.Replace(step, "n=1", "n=0,n=1", 1), binding + strings.Replace(step, "n=0", "n=2,n=0", 1),
		binding + strings.Replace(step, "n=1", "n=1,", 1),
	} {
		if _, err := sys.ParseTrace([]byte(header + bad)); err == nil {
			t.Errorf("accepted invalid trace: %q", bad)
		}
	}
	for _, modify := range []func(*core.Trace){
		func(tr *core.Trace) { tr.Binding.Version = "9.9" }, func(tr *core.Trace) { tr.Version = "9.9" },
		func(tr *core.Trace) { tr.Binding.SystemName = "Different" }, func(tr *core.Trace) { tr.Binding.ContractIRHash = "wrong" },
	} {
		tr, err := sys.ParseTrace([]byte(header + "binding counter " + sys.ContractIRHash() + "\n" + step))
		if err != nil {
			t.Fatal(err)
		}
		if r := sys.ReplayTrace(tr); r.Body.Verdict != core.VerdictConforms {
			t.Fatal(r)
		}
		modify(tr)
		if r := sys.ReplayTrace(tr); r.Body.Verdict != core.VerdictInvalid {
			t.Errorf("accepted bad binding: %+v", r)
		}
	}
	transfer := mustLoad(t, transferScon)
	if _, err := transfer.ParseTrace([]byte(header + binding + "0|a=4,b=6|move|m=11,m=4|Ok()|a=0,b=10")); err == nil {
		t.Fatal("accepted duplicate input")
	}
	for _, tc := range []struct {
		step    string
		verdict core.ReceiptVerdict
		key     string
	}{
		{"0|a=4,b=6|move|m=11|Excluded:requires.funds|a=4,b=6", core.VerdictInvalid, "OutOfDomain.m"},
		{"0|a=4,b=6|move|-|Failed|?", core.VerdictInvalid, "InvalidRequest.move"},
		{"0|a=4,b=6|move|m=4|Failed|?", core.VerdictViolates, "provider.failed"},
		{"0|a=4,b=6|move|m=4|?|?", core.VerdictIncomplete, ""},
		{"0|a=4,b=6|move|m=4|Excluded:requires.funds|?", core.VerdictViolates, "binding.response"},
		{"0|a=4,b=6|move|?|Ok()|a=4,b=6", core.VerdictIncomplete, ""},
	} {
		tr, err := transfer.ParseTrace([]byte(header + binding + tc.step))
		if err != nil {
			t.Fatal(err)
		}
		r := transfer.ReplayTrace(tr)
		if r.Body.Verdict != tc.verdict || r.Body.FailureKey != tc.key || len(r.Body.ExcludedIndices) != 0 {
			t.Errorf("wrong verdict: %+v", r)
		}
	}
	tr, err := sys.ParseTrace([]byte(header + binding + "0|n=2|inc|-|Excluded:requires.room|n=2"))
	if err != nil {
		t.Fatal(err)
	}
	tr.Steps[0].Response.Value = core.IntValue(3)
	if r := sys.ReplayTrace(tr); r.Body.Verdict != core.VerdictInvalid {
		t.Fatalf("accepted excluded payload: %+v", r)
	}
}

func TestPartialExclusionEvidence(t *testing.T) {
	sys := mustLoad(t, transferScon)
	for _, tc := range []struct {
		evidence string
		verdict  core.ReceiptVerdict
		key      string
	}{
		{"Ok()|?", core.VerdictViolates, "binding.response"},
		{"Excluded:requires.other|?", core.VerdictViolates, "binding.response"},
		{"?|a=3,b=7", core.VerdictViolates, "binding.stasis"},
		{"?|a=4,b=6", core.VerdictIncomplete, ""},
		{"Excluded:requires.funds|?", core.VerdictIncomplete, ""},
		{"?|?", core.VerdictIncomplete, ""},
	} {
		tr, err := sys.ParseTrace([]byte("scon-trace 0.1\nbinding transfer\n0|a=4,b=6|move|m=5|" + tc.evidence))
		if err != nil {
			t.Fatal(err)
		}
		r := sys.ReplayTrace(tr)
		b := r.Body
		if !r.VerifyID() || b.Verdict != tc.verdict || b.FailureKey != tc.key || b.ConformingCount != 0 ||
			!slices.Equal(b.ExcludedIndices, []int{0}) || b.BreakIndex == nil || *b.BreakIndex != 0 {
			t.Errorf("%s: %+v", tc.evidence, b)
		}
	}
}

func TestMalformedIntegerInReplay(t *testing.T) {
	sys := mustLoad(t, counterScon)
	tr, err := sys.ParseTrace([]byte("scon-trace 0.1\nbinding counter\n0|n=2|inc|-|Excluded:requires.room|n=2"))
	if err != nil {
		t.Fatal(err)
	}
	tr.Steps[0].Post["n"] = core.Value{Kind: "Int"}
	r := sys.ReplayTrace(tr)
	if !r.VerifyID() || r.Body.Verdict != core.VerdictViolates || r.Body.FailureKey != "binding.stasis" {
		t.Fatalf("malformed post-state accepted: %+v", r.Body)
	}
}

func TestEveryReceiptFieldBound(t *testing.T) {
	sys := mustLoad(t, counterScon)
	tr, err := sys.ParseTrace([]byte("scon-trace 0.1\nbinding counter\n0|n=2|inc|-|Excluded:requires.room|n=2"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < reflect.TypeOf(core.ReceiptBody{}).NumField(); i++ {
		r := sys.ReplayTrace(tr)
		v := reflect.ValueOf(&r.Body).Elem().Field(i)
		switch v.Kind() {
		case reflect.String:
			v.SetString(v.String() + " altered")
		case reflect.Int:
			v.SetInt(v.Int() + 1)
		case reflect.Pointer:
			v.Set(reflect.ValueOf(intPtr(5)))
		case reflect.Slice:
			v.SetZero()
		default:
			t.Fatalf("untested field %d", i)
		}
		if r.VerifyID() {
			t.Errorf("%s is unbound", reflect.TypeOf(r.Body).Field(i).Name)
		}
	}
}
