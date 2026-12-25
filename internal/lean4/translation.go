package lean4

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/scon-lang/scon/internal/stackir"
	"github.com/scon-lang/scon/internal/typed"
)

//go:embed Translation.lean
var semantics string

// Preserve the literal document through Lean's ordinary (non-interpolating)
// string syntax. The only raw control characters valid in JSON are whitespace.
var leanEscapes = strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "\\r", "\t", "\\t")

func translationSource(c *typed.Contract, ir []byte, negative bool, w *stackir.Witness) (string, []Theorem) {
	var s strings.Builder
	s.WriteString(semantics)
	fmt.Fprintf(&s, `
namespace SCON
-- SCON SHA-256: %s
-- IR SHA-256: %s
def original : Rule := scon_rule%% "%s"
def candidate : Image := stack_ir%% "%s"
`, c.Summary().Digest, digest(string(ir)), leanEscapes.Replace(c.Source()), leanEscapes.Replace(string(ir)))
	goals := []Theorem{
		{Name: "SCON.compile_correct", Phase: "compiler", Property: "stack_preservation", Statement: "Compiled expressions push the reference value and preserve the underlying stack for any continuation."},
		{Name: "SCON.rule_correct", Phase: "compiler", Property: "rule_preservation", Statement: "The Lean compiler preserves the numeric result and ordered truth values of all named checks."},
		{Name: "SCON.decision_correct", Phase: "compiler", Property: "decision_preservation", Statement: "Applying bounds and taking the first failed check preserves the final decision."},
	}
	theorem := func(name, statement, proof string) {
		fmt.Fprintf(&s, "\ntheorem %s %s := by\n%s\n#print axioms %s\n", name, statement, proof, name)
		goals = append(goals, Theorem{Name: "SCON." + name, Phase: "artifact", Property: name, Statement: statement})
	}
	if !negative {
		theorem("artifact_matches", ": candidate = lower original", "  decide")
		theorem("translation_correct", "(x : Int) : stackView candidate x = some (sourceView original x)", "  rw [artifact_matches]\n  exact rule_correct original x")
		theorem("decision_equivalent", "(x : Int) : irDecision candidate x = some (sourceDecision original x)", "  rw [artifact_matches]\n  exact decision_correct original x")
	} else {
		theorem("artifact_differs", ": candidate ≠ lower original", "  decide")
		if w != nil {
			observed := fmt.Sprintf(": (sourceView original %s).1 = (%s : Int) ∧\n    (stackView candidate %s).map Prod.fst = some (%s : Int)", w.Input, w.Source, w.Input, w.Target)
			theorem("observed_results", observed, "  decide")
			target := fmt.Sprintf(".ok (%s : Int)", w.Target)
			if w.Rejected != "" {
				target = fmt.Sprintf(".rejected \"%s\"", leanEscapes.Replace(w.Rejected))
			}
			decisions := fmt.Sprintf(": sourceDecision original %s = .ok (%s : Int) ∧\n    irDecision candidate %s = some (%s) ∧\n    irDecision candidate %s ≠ some (sourceDecision original %s)", w.Input, w.Source, w.Input, target, w.Input, w.Input)
			theorem("different_decisions", decisions, "  decide")
		}
	}
	s.WriteString("\nend SCON\n")
	return s.String(), goals
}

// VerifyIR binds a kernel-checked compiler theorem to an exact serialized
// artifact. A failed equality proof is never itself evidence of inequality.
func VerifyIR(ctx context.Context, c *typed.Contract, ir []byte) Bundle {
	if c == nil {
		return Bundle{Report: Report{Status: "UNSUPPORTED", Reason: "missing typed contract"}}
	}
	s := c.Summary()
	b := Bundle{Report: Report{Status: "INCONCLUSIVE", Scope: "scon_scalar_to_stack_ir", Rule: s.Rule, Revision: s.Revision, Digest: s.Digest, Generator: "scon-stack-lean4/1", Toolchain: Toolchain}}
	r := &b.Report
	r.Assumptions = []string{
		"The Draft 3 loader checks numeric kinds, scales, currencies, ranges and pure operations.",
		"JSON readers and elaboration faithfully reify the rule and image. The theorem starts at these decoded values.",
		"The model uses exact integer coefficients and reports the first failed check. External runtimes and business approval are outside its scope.",
	}
	generated, err := stackir.Compile(c)
	if err != nil {
		r.Status = "UNSUPPORTED"
		r.Reason = err.Error()
		return b
	}
	if ir == nil {
		ir = generated
	}
	if err := stackir.Validate(c, ir); err != nil {
		r.Status = "INVALID_IR"
		r.Reason = err.Error()
		return b
	}
	b.IR = ir
	r.IRHash = digest(string(ir))
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	ch, err := openChecker(ctx, checkerPath, r)
	if err != nil {
		r.Reason = err.Error()
		return b
	}
	defer os.RemoveAll(ch.dir)
	// Byte differences choose the cheaper proof to try first. Only Lean
	// determines the result, including for reformatted JSON or a compiler bug.
	different := !bytes.Equal(ir, generated)
	for _, negative := range []bool{different, !different} {
		var witness *stackir.Witness
		if negative {
			witness = stackir.Probe(c, ir)
		}
		source, goals := translationSource(c, ir, negative, witness)
		checked, err := ch.check(ctx, source)
		if err != nil {
			r.Reason = err.Error()
			return b
		}
		if !checked.clean {
			r.Diagnostic = checked.diagnostic
			continue
		}
		if len(checked.accepted) != len(goals) {
			r.Reason = "unexpected axiom report count"
			return b
		}
		for i, g := range goals {
			deps, ok := checked.accepted[strings.TrimPrefix(g.Name, "SCON.")]
			if !ok {
				r.Reason = "missing clean axiom report for " + g.Name
				return b
			}
			goals[i].Status = "PROVED"
			goals[i].Axioms = deps
		}
		b.Source, b.Checked = source, source
		r.SourceHash = digest(source)
		r.CheckedHash = r.SourceHash
		r.Theorems = goals
		r.Status = "ALL_CHECKED"
		r.Diagnostic = ""
		if negative {
			r.Status = "IR_MISMATCH"
			r.Counterexample = witness
			r.Reason = "decoded instructions or named checks differ from the reference compiler"
		}
		return b
	}
	r.Reason = "neither translation equality nor a discrepancy was certified"
	return b
}
