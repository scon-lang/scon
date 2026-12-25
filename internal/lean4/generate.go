// Package lean4 translates validated SCON graphs into auditable Lean source.
// Only the resulting mathematical model is in scope for a proof.
package lean4

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/scon-lang/scon/internal/typed"
)

const (
	Version   = "4.19.0"
	Toolchain = "leanprover/lean4:v" + Version
	Generator = "scon-lean4/1"
)

type obligation struct {
	name, phase, property, statement, proof string
}

// A plan is internal. No entry point accepts Lean text from a caller.
type plan struct {
	header      string
	assumptions []string
	goals       []obligation
}

type scalar struct{ Type, Currency, Scale, Min, Max string }
type document struct {
	Input, Output scalar
	Expression    any
	Guarantees    map[string]map[string]any
	Examples      []struct{ Input any }
}

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

// Generate is deterministic and does not run Lean.
func Generate(c *typed.Contract) (string, error) {
	p, err := lower(c)
	if err != nil {
		return "", err
	}
	return p.source(p.goals), nil
}

func (p plan) source(goals []obligation) string {
	var b strings.Builder
	b.WriteString(p.header)
	for _, g := range goals {
		fmt.Fprintf(&b, "\ntheorem %s %s := by\n%s\n#print axioms %s\n", g.name, g.statement, g.proof, g.name)
	}
	b.WriteString("\nend SCON\n")
	return b.String()
}

func (s scalar) numeric() bool {
	return s.Type == "Money" || s.Type == "Integer" || s.Type == "Decimal"
}

// Canonical fixed-point strings have already passed Draft 3 validation.
// Lean receives only freshly formatted integer coefficients, never raw text.
func coefficient(s string) string {
	n, err := strconv.ParseUint(strings.Replace(s, ".", "", 1), 10, 63)
	if err != nil {
		panic("invalid validated SCON coefficient")
	}
	return strconv.FormatUint(n, 10)
}

func lower(c *typed.Contract) (plan, error) {
	var p plan
	if c == nil || c.Summary().Specification != typed.GuaranteedSpecification {
		return p, errors.New("requires SCON Draft 3")
	}
	if c.Summary().Contracts != 1 {
		return p, errors.New("the Lean backend supports standalone contracts only")
	}
	// Re-read the same immutable bytes checked by typed.Load. The translation
	// deliberately does not call the executable evaluator to infer a formula.
	var doc document
	if err := json.Unmarshal([]byte(c.Source()), &doc); err != nil {
		return p, err
	}
	if !doc.Input.numeric() || !doc.Output.numeric() {
		return p, errors.New("input and output must be Money, Integer or Decimal")
	}
	if c.Summary().Properties > 64 {
		return p, errors.New("more than 64 clauses")
	}
	body, err := lowerTerm(doc.Expression)
	if err != nil {
		return p, fmt.Errorf("body: %w", err)
	}
	var h strings.Builder
	fmt.Fprintf(&h, `import Std

-- %s · %s @ %s
-- Amounts are exact signed integers in units of the declared scale.
namespace SCON

def contractSHA256 : String := "%s"

def discountFloor (amount rate base : Int) : Int :=
  amount - (amount * rate) / base

`, Generator, c.Summary().Rule, c.Summary().Revision, c.Summary().Digest)
	simp := "admitted, evaluate, discountFloor"
	for _, side := range []struct {
		name string
		s    scalar
	}{{"input", doc.Input}, {"output", doc.Output}} {
		scale := side.s.Scale
		if scale == "" {
			scale = "0"
		}
		fmt.Fprintf(&h, "-- %s: %s, scale %s\n", side.name, side.s.Type, scale)
		if side.s.Type == "Money" {
			fmt.Fprintf(&h, "def %sCurrency : String := %q\n", side.name, side.s.Currency)
			simp += ", " + side.name + "Currency"
		}
	}
	// A definition with a constant result can legitimately ignore its input.
	binder := "x"
	if !strings.Contains(body.code, "x") {
		binder = "_x"
	}
	fmt.Fprintf(&h, "\ndef evaluate (%s : Int) : Int :=\n  %s\n", binder, body.code)
	bounds := fmt.Sprintf("(%s ≤ x ∧ x ≤ %s)", coefficient(doc.Input.Min), coefficient(doc.Input.Max))
	conditions := []string{bounds}
	p.assumptions = []string{bounds}
	reqs := doc.Guarantees["requires"]
	for _, name := range slices.Sorted(maps.Keys(reqs)) {
		predicate, err := lowerTerm(reqs[name])
		if err != nil {
			return p, fmt.Errorf("requires.%s: %w", name, err)
		}
		conditions = append(conditions, predicate.code)
		p.assumptions = append(p.assumptions, name+": "+predicate.code)
		fmt.Fprintf(&h, "\n-- requires.%s: %s", name, predicate.code)
	}
	fmt.Fprintf(&h, "\ndef admitted (x : Int) : Prop :=\n  %s\n", strings.Join(conditions, " ∧\n  "))
	p.header = h.String()
	witness := doc.Examples[0].Input
	if doc.Input.Type == "Money" {
		witness = witness.(map[string]any)["amount"]
	}
	p.goals = append(p.goals, obligation{"domain_witness", "domain", "nonempty", ": admitted " + coefficient(witness.(string)), "  unfold admitted\n  decide"})
	auto := "  simp [" + simp + "] at *\n  repeat' first | trivial | split at * | omega"
	add := func(phase, name, prop string) {
		p.goals = append(p.goals, obligation{phase + "_" + name, phase, name, "(x : Int) (_h : admitted x) : " + prop, auto})
	}
	add("domain", "output_range", fmt.Sprintf("(%s ≤ evaluate x ∧ evaluate x ≤ %s)", coefficient(doc.Output.Min), coefficient(doc.Output.Max)))
	for _, phase := range []string{"ensures", "invariants"} {
		predicates := doc.Guarantees[phase]
		for _, name := range slices.Sorted(maps.Keys(predicates)) {
			term, err := lowerTerm(predicates[name])
			if err != nil {
				return p, fmt.Errorf("%s.%s: %w", phase, name, err)
			}
			add(phase, name, term.code)
		}
	}
	return p, nil
}

type term struct {
	code     string
	currency string
	prop     bool
}

func proposition(code string) term { return term{code: code, prop: true} }

func lowerTerm(raw any) (term, error) {
	switch v := raw.(type) {
	case bool:
		if v {
			return proposition("True"), nil
		}
		return proposition("False"), nil
	case string:
		switch v {
		case "input":
			return term{code: "x", currency: "inputCurrency"}, nil
		case "output":
			return term{code: "(evaluate x)", currency: "outputCurrency"}, nil
		}
	}
	a, ok := raw.([]any)
	if !ok || len(a) < 2 {
		return term{}, errors.New("unsupported atom")
	}
	op := a[0].(string)
	switch op {
	case "integer", "decimal", "money":
		t := term{code: "(" + coefficient(a[len(a)-1].(string)) + " : Int)"}
		if op == "money" {
			t.currency = strconv.Quote(a[1].(string))
		}
		return t, nil
	case "discount_floor":
		rate, ok := a[2].([]any)
		if !ok || rate[0] != "decimal" {
			return term{}, errors.New("discount_floor requires a literal decimal rate")
		}
		price, err := lowerTerm(a[1])
		if err != nil {
			return term{}, err
		}
		s := rate[1].(string)
		_, fraction, _ := strings.Cut(s, ".")
		base := "1" + strings.Repeat("0", len(fraction))
		return term{code: fmt.Sprintf("(discountFloor %s %s %s)", price.code, coefficient(s), base), currency: price.currency}, nil
	case "ge", "eq", "not", "and", "if", "add", "sub", "same_currency":
	default:
		return term{}, fmt.Errorf("unsupported operator %q", op)
	}
	args := make([]term, len(a)-1)
	for i, value := range a[1:] {
		t, err := lowerTerm(value)
		if err != nil {
			return term{}, err
		}
		args[i] = t
	}
	left := args[0]
	if op == "not" {
		return proposition("(¬ " + left.code + ")"), nil
	}
	right := args[1]
	pair := func(symbol string) string { return "(" + left.code + " " + symbol + " " + right.code + ")" }
	switch op {
	case "ge":
		return proposition(pair("≥")), nil
	case "and":
		return proposition(pair("∧")), nil
	case "eq":
		if left.prop {
			return proposition(pair("↔")), nil
		}
		return proposition(pair("=")), nil
	case "same_currency":
		return proposition("(" + left.currency + " = " + right.currency + ")"), nil
	case "if":
		return term{fmt.Sprintf("(if %s then %s else %s)", left.code, right.code, args[2].code), right.currency, right.prop}, nil
	case "add":
		return term{code: pair("+"), currency: left.currency}, nil
	case "sub":
		return term{code: pair("-"), currency: left.currency}, nil
	}
	return term{}, errors.New("unsupported term")
}
