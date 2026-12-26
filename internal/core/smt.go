package core

import (
	"bytes"
	"context"
	"fmt"
	"math/big"
	"os/exec"
	"strings"
	"time"
)

// SMTObligation is one standalone QF_LIA SMT-LIB2 query with its semantic role.
type SMTObligation struct {
	Name    string // e.g., "init_fits", "inductive_move", "witness_move"
	Kind    string // "init", "inductive", "witness"
	Feature string // empty for "init"
	Script  string // complete self-contained SMT-LIB2 script
}

// SMTPlan holds all deterministic QF_LIA obligations derived from a System.
type SMTPlan struct {
	SystemName     string
	ContractIRHash string
	Logic          string
	Obligations    []SMTObligation
}

// SMTObligationResult records the solver outcome for a single obligation.
type SMTObligationResult struct {
	Name         string
	Kind         string
	Feature      string
	SolverStatus string // "unsat", "sat", "unknown", "error"
	ReplayedKey  string // when an inductive sat witness is replayed through Step
	Diagnostic   string
}

// SMTStatus classifies the overall symbolic verification result.
type SMTStatus string

const (
	// SMTSymbolicUnsat means initialization and all inductive safety queries
	// returned unsat, and every feature had a satisfiable admission witness.
	// Note: this depends on the SMT solver TCB and is distinct from a Lean kernel check.
	SMTSymbolicUnsat SMTStatus = "SymbolicUnsat"
	// SMTInductiveCounterexample means an inductive safety query returned sat.
	// The witness state may be reachable or unreachable (see MATHEMATICAL_FOUNDATION.md).
	SMTInductiveCounterexample SMTStatus = "InductiveCounterexample"
	// SMTIncomplete means solver unavailable, timeout, unknown, or vacuous feature.
	SMTIncomplete SMTStatus = "Incomplete"
	// SMTUnsupported means the system contains constructs outside QF_LIA inductive checks
	// (such as behavioral relation features).
	SMTUnsupported SMTStatus = "Unsupported"
)

// SMTReport summarizes a live solver run over an SMTPlan.
type SMTReport struct {
	Status         SMTStatus
	Reason         string
	SystemName     string
	ContractIRHash string
	Logic          string
	Solver         string
	SolverVersion  string
	Results        []SMTObligationResult
}

// EmitSMT lowers a validated reference-model System into deterministic QF_LIA
// SMT-LIB2 obligations without running any solver.
func EmitSMT(sys *System) (*SMTPlan, error) {
	if sys == nil {
		return nil, fmt.Errorf("missing system")
	}
	for _, f := range sys.Features {
		if f.Relation {
			return nil, fmt.Errorf("behavioral relation feature %q is outside QF_LIA inductive model checks", f.Name)
		}
	}

	plan := &SMTPlan{
		SystemName:     sys.Name,
		ContractIRHash: sys.ContractIRHash(),
		Logic:          "QF_LIA",
	}

	// 1. Initialization obligation: assert NOT (initFits && V(init)).
	initScript := emitInitSMT(sys)
	plan.Obligations = append(plan.Obligations, SMTObligation{
		Name:   "init_fits",
		Kind:   "init",
		Script: initScript,
	})

	// 2. Per-feature inductive preservation and non-vacuity witness obligations.
	for _, feat := range sys.Features {
		plan.Obligations = append(plan.Obligations, SMTObligation{
			Name:    "inductive_" + feat.Name,
			Kind:    "inductive",
			Feature: feat.Name,
			Script:  emitFeatureInductiveSMT(sys, feat),
		})
		plan.Obligations = append(plan.Obligations, SMTObligation{
			Name:    "witness_" + feat.Name,
			Kind:    "witness",
			Feature: feat.Name,
			Script:  emitFeatureWitnessSMT(sys, feat),
		})
	}

	return plan, nil
}

type smtVal struct {
	carrier Carrier
	atom    string            // SMT term for Bool, Int, or Enum tag
	fields  map[string]smtVal // flattened fields for Record
}

type smtBuilder struct {
	sys       *System
	decls     []string
	hoisted   []string
	divCount  int
	enumIndex map[string]map[string]int
}

func newSMTBuilder(sys *System) *smtBuilder {
	ei := make(map[string]map[string]int, len(sys.enums))
	for _, td := range sys.Types {
		if td.Kind == "enum" {
			m := make(map[string]int, len(td.Cases))
			for idx, c := range td.Cases {
				m[c] = idx
			}
			ei[td.Name] = m
		}
	}
	return &smtBuilder{sys: sys, enumIndex: ei}
}

func smtInt(v *big.Int) string {
	if v.Sign() < 0 {
		abs := new(big.Int).Abs(v)
		return "(- " + abs.String() + ")"
	}
	return v.String()
}

func smtAnd(terms []string) string {
	if len(terms) == 0 {
		return "true"
	}
	if len(terms) == 1 {
		return terms[0]
	}
	return "(and " + strings.Join(terms, " ") + ")"
}

func (b *smtBuilder) declareDomain(prefix string, dom Domain) (smtVal, []string) {
	switch dom.Kind {
	case "boolean":
		b.decls = append(b.decls, fmt.Sprintf("(declare-const %s Bool)", prefix))
		return smtVal{carrier: Carrier{Kind: "Bool"}, atom: prefix}, nil
	case "interval":
		b.decls = append(b.decls, fmt.Sprintf("(declare-const %s Int)", prefix))
		c := fmt.Sprintf("(and (<= %s %s) (<= %s %s))", smtInt(dom.Lo), prefix, prefix, smtInt(dom.Hi))
		return smtVal{carrier: Carrier{Kind: "Int"}, atom: prefix}, []string{c}
	case "named":
		if cases, isEnum := b.enumIndex[dom.Name]; isEnum {
			b.decls = append(b.decls, fmt.Sprintf("(declare-const %s Int)", prefix))
			hi := big.NewInt(int64(len(cases) - 1))
			c := fmt.Sprintf("(and (<= 0 %s) (<= %s %s))", prefix, prefix, smtInt(hi))
			return smtVal{carrier: Carrier{Kind: "Enum", Name: dom.Name}, atom: prefix}, []string{c}
		}
		rec := b.sys.records[dom.Name]
		fields := make(map[string]smtVal, len(rec.Fields))
		var conds []string
		for _, f := range rec.Fields {
			fv, fc := b.declareDomain(prefix+"."+f.Name, f.Domain)
			fields[f.Name] = fv
			conds = append(conds, fc...)
		}
		return smtVal{carrier: Carrier{Kind: "Record", Name: dom.Name}, fields: fields}, conds
	case "unit":
		return smtVal{carrier: Carrier{Kind: "Unit"}}, nil
	default:
		panic("unsupported domain kind in SMT: " + dom.Kind)
	}
}

func (b *smtBuilder) domainFits(val smtVal, dom Domain) []string {
	switch dom.Kind {
	case "boolean", "unit":
		return nil
	case "interval":
		return []string{fmt.Sprintf("(and (<= %s %s) (<= %s %s))", smtInt(dom.Lo), val.atom, val.atom, smtInt(dom.Hi))}
	case "named":
		if cases, isEnum := b.enumIndex[dom.Name]; isEnum {
			hi := big.NewInt(int64(len(cases) - 1))
			return []string{fmt.Sprintf("(and (<= 0 %s) (<= %s %s))", val.atom, val.atom, smtInt(hi))}
		}
		rec := b.sys.records[dom.Name]
		var conds []string
		for _, f := range rec.Fields {
			conds = append(conds, b.domainFits(val.fields[f.Name], f.Domain)...)
		}
		return conds
	default:
		panic("unsupported domain kind in SMT fits: " + dom.Kind)
	}
}

func (b *smtBuilder) eqVal(a, c smtVal) string {
	if a.carrier.Kind == "Record" {
		rec := b.sys.records[a.carrier.Name]
		parts := make([]string, 0, len(rec.Fields))
		for _, f := range rec.Fields {
			parts = append(parts, b.eqVal(a.fields[f.Name], c.fields[f.Name]))
		}
		return smtAnd(parts)
	}
	if a.carrier.Kind == "Unit" {
		return "true"
	}
	return fmt.Sprintf("(= %s %s)", a.atom, c.atom)
}

func (b *smtBuilder) iteVal(cond string, yes, no smtVal) smtVal {
	if yes.carrier.Kind == "Record" {
		rec := b.sys.records[yes.carrier.Name]
		fields := make(map[string]smtVal, len(rec.Fields))
		for _, f := range rec.Fields {
			fields[f.Name] = b.iteVal(cond, yes.fields[f.Name], no.fields[f.Name])
		}
		return smtVal{carrier: yes.carrier, fields: fields}
	}
	return smtVal{
		carrier: yes.carrier,
		atom:    fmt.Sprintf("(ite %s %s %s)", cond, yes.atom, no.atom),
	}
}

type smtEnv struct {
	params  map[string]smtVal
	current map[string]smtVal
	pre     map[string]smtVal
	post    map[string]smtVal
	result  *smtVal
}

func (b *smtBuilder) lowerExpr(e Expr, env smtEnv) smtVal {
	switch node := e.(type) {
	case *IntLit:
		return smtVal{carrier: node.Carrier(), atom: smtInt(node.Value)}
	case *BoolLit:
		if node.Value {
			return smtVal{carrier: node.Carrier(), atom: "true"}
		}
		return smtVal{carrier: node.Carrier(), atom: "false"}
	case *EnumVal:
		idx := b.enumIndex[node.TypeName][node.CaseName]
		return smtVal{carrier: node.Carrier(), atom: fmt.Sprintf("%d", idx)}
	case *RefExpr:
		switch node.Kind {
		case "param":
			return env.params[node.Name]
		case "current":
			return env.current[node.Name]
		case "pre":
			return env.pre[node.Name]
		case "post":
			return env.post[node.Name]
		case "result":
			return *env.result
		}
	case *ConstructExpr:
		fields := make(map[string]smtVal, len(node.Entries))
		for _, ent := range node.Entries {
			fields[ent.Name] = b.lowerExpr(ent.Expr, env)
		}
		return smtVal{carrier: node.Carrier(), fields: fields}
	case *ProjectExpr:
		recVal := b.lowerExpr(node.Target, env)
		return recVal.fields[node.Field]
	case *CallExpr:
		rule := b.sys.ruleMap[node.RuleName]
		childParams := make(map[string]smtVal, len(rule.Formals))
		for i, fm := range rule.Formals {
			// Bind the argument once, even if the rule refers to it many times.
			arg := b.lowerExpr(node.Args[i], env)
			name := fmt.Sprintf("__arg_%d", len(b.decls))
			sort := "Int"
			if fm.Carrier.Kind == "Bool" {
				sort = "Bool"
			}
			b.decls = append(b.decls, fmt.Sprintf("(declare-const %s %s)", name, sort))
			b.hoisted = append(b.hoisted, fmt.Sprintf("(assert (= %s %s))", name, arg.atom))
			childParams[fm.Name] = smtVal{carrier: fm.Carrier, atom: name}
		}
		return b.lowerExpr(rule.Body, smtEnv{params: childParams})
	case *UnaryExpr:
		arg := b.lowerExpr(node.Arg, env)
		return smtVal{carrier: node.Carrier(), atom: fmt.Sprintf("(not %s)", arg.atom)}
	case *MulConstExpr:
		arg := b.lowerExpr(node.Arg, env)
		// The portable QF_LIA product has a numeral and a variable, even
		// when the source operand was a sum, conditional, or constant.
		name := fmt.Sprintf("__factor_%d", len(b.decls))
		b.decls = append(b.decls, "(declare-const "+name+" Int)")
		b.hoisted = append(b.hoisted, fmt.Sprintf("(assert (= %s %s))", name, arg.atom))
		product := fmt.Sprintf("(* %s %s)", new(big.Int).Abs(node.Coeff), name)
		if node.Coeff.Sign() < 0 {
			product = "(- " + product + ")"
		}
		return smtVal{carrier: node.Carrier(), atom: product}
	case *DivFloorExpr:
		dividend := b.lowerExpr(node.Dividend, env)
		b.divCount++
		qName := fmt.Sprintf("__div_q_%d", b.divCount)
		dStr := smtInt(node.Divisor)
		b.decls = append(b.decls, fmt.Sprintf("(declare-const %s Int)", qName))
		// Exact mathematical floor constraint kept outside negated properties:
		// d*q <= a  /\  a < d*q + d  (for literal d > 0).
		b.hoisted = append(b.hoisted, fmt.Sprintf(
			"(assert (and (<= (* %s %s) %s) (< %s (+ (* %s %s) %s))))",
			dStr, qName, dividend.atom, dividend.atom, dStr, qName, dStr,
		))
		return smtVal{carrier: node.Carrier(), atom: qName}
	case *IfExpr:
		cond := b.lowerExpr(node.Cond, env)
		yes := b.lowerExpr(node.Yes, env)
		no := b.lowerExpr(node.No, env)
		return b.iteVal(cond.atom, yes, no)
	case *BinaryExpr:
		l := b.lowerExpr(node.Left, env)
		r := b.lowerExpr(node.Right, env)
		switch node.Op {
		case "add":
			return smtVal{carrier: node.Carrier(), atom: fmt.Sprintf("(+ %s %s)", l.atom, r.atom)}
		case "sub":
			return smtVal{carrier: node.Carrier(), atom: fmt.Sprintf("(- %s %s)", l.atom, r.atom)}
		case "and":
			return smtVal{carrier: node.Carrier(), atom: fmt.Sprintf("(and %s %s)", l.atom, r.atom)}
		case "or":
			return smtVal{carrier: node.Carrier(), atom: fmt.Sprintf("(or %s %s)", l.atom, r.atom)}
		case "lt":
			return smtVal{carrier: node.Carrier(), atom: fmt.Sprintf("(< %s %s)", l.atom, r.atom)}
		case "le":
			return smtVal{carrier: node.Carrier(), atom: fmt.Sprintf("(<= %s %s)", l.atom, r.atom)}
		case "eq":
			return smtVal{carrier: node.Carrier(), atom: b.eqVal(l, r)}
		}
	}
	panic("unsupported expr in SMT lowering")
}

func emitInitSMT(sys *System) string {
	b := newSMTBuilder(sys)
	initState := make(map[string]smtVal, len(sys.States))
	var checks []string
	for _, st := range sys.States {
		v := b.lowerExpr(st.Init, smtEnv{})
		initState[st.Name] = v
		checks = append(checks, b.domainFits(v, st.Domain)...)
	}
	for _, inv := range sys.Invariants {
		checks = append(checks, b.lowerExpr(inv.Expr, smtEnv{current: initState}).atom)
	}

	var out strings.Builder
	fmt.Fprintf(&out, "; SCON 0.1 QF_LIA init obligation · system=%s · ir=%s\n", sys.Name, sys.ContractIRHash())
	out.WriteString("(set-logic QF_LIA)\n")
	for _, d := range b.decls {
		out.WriteString(d + "\n")
	}
	for _, h := range b.hoisted {
		out.WriteString(h + "\n")
	}
	fmt.Fprintf(&out, "(assert (not %s))\n", smtAnd(checks))
	out.WriteString("(check-sat)\n")
	return out.String()
}

func emitFeatureInductiveSMT(sys *System, feat Feature) string {
	b := newSMTBuilder(sys)
	pre := make(map[string]smtVal, len(sys.States))
	var premises []string

	// Pre-state domain membership s in S.
	for _, st := range sys.States {
		v, conds := b.declareDomain("pre__"+st.Name, st.Domain)
		pre[st.Name] = v
		premises = append(premises, conds...)
	}
	// Pre-state invariants V(s).
	for _, inv := range sys.Invariants {
		premises = append(premises, b.lowerExpr(inv.Expr, smtEnv{current: pre}).atom)
	}
	// Request input domain membership x in X_f.
	params := make(map[string]smtVal, len(feat.Inputs))
	for _, in := range feat.Inputs {
		v, conds := b.declareDomain("in__"+in.Name, in.Domain)
		params[in.Name] = v
		premises = append(premises, conds...)
	}
	// Assumptions A_f(s, x) and caller requirements P_f(s, x).
	preEnv := smtEnv{params: params, pre: pre}
	for _, cl := range feat.Assumptions {
		premises = append(premises, b.lowerExpr(cl.Expr, preEnv).atom)
	}
	for _, cl := range feat.Requirements {
		premises = append(premises, b.lowerExpr(cl.Expr, preEnv).atom)
	}

	// Raw candidate B_f(s, x) = (y, t) — intentionally NOT range-clamped before negating G.
	post := make(map[string]smtVal, len(sys.States))
	for _, u := range feat.Unchanged {
		post[u] = pre[u]
	}
	for _, ne := range feat.NextFields {
		post[ne.Name] = b.lowerExpr(ne.Expr, preEnv)
	}
	var resPtr *smtVal
	if feat.Output != nil {
		rv := b.lowerExpr(feat.Output, preEnv)
		resPtr = &rv
	}

	// Provider guarantee G_f(s, x, y, t): Fits(y, t) /\ Frame /\ Q_f /\ W(s, t) /\ V(t).
	var guarantees []string
	for _, st := range sys.States {
		guarantees = append(guarantees, b.domainFits(post[st.Name], st.Domain)...)
	}
	if resPtr != nil {
		guarantees = append(guarantees, b.domainFits(*resPtr, feat.ResultDomain)...)
	}
	for _, u := range feat.Unchanged {
		guarantees = append(guarantees, b.eqVal(post[u], pre[u]))
	}
	postEnv := smtEnv{params: params, pre: pre, post: post, result: resPtr}
	for _, cl := range feat.Postconditions {
		guarantees = append(guarantees, b.lowerExpr(cl.Expr, postEnv).atom)
	}
	for _, cl := range sys.Steps {
		guarantees = append(guarantees, b.lowerExpr(cl.Expr, smtEnv{pre: pre, post: post}).atom)
	}
	for _, inv := range sys.Invariants {
		guarantees = append(guarantees, b.lowerExpr(inv.Expr, smtEnv{current: post}).atom)
	}

	var out strings.Builder
	fmt.Fprintf(&out, "; SCON 0.1 QF_LIA inductive obligation · system=%s · feature=%s · ir=%s\n", sys.Name, feat.Name, sys.ContractIRHash())
	out.WriteString("(set-logic QF_LIA)\n")
	for _, d := range b.decls {
		out.WriteString(d + "\n")
	}
	for _, h := range b.hoisted {
		out.WriteString(h + "\n")
	}
	for _, p := range premises {
		fmt.Fprintf(&out, "(assert %s)\n", p)
	}
	fmt.Fprintf(&out, "(assert (not %s))\n", smtAnd(guarantees))
	out.WriteString("(check-sat)\n")
	return out.String()
}

func emitFeatureWitnessSMT(sys *System, feat Feature) string {
	b := newSMTBuilder(sys)
	pre := make(map[string]smtVal, len(sys.States))
	var premises []string

	for _, st := range sys.States {
		v, conds := b.declareDomain("pre__"+st.Name, st.Domain)
		pre[st.Name] = v
		premises = append(premises, conds...)
	}
	for _, inv := range sys.Invariants {
		premises = append(premises, b.lowerExpr(inv.Expr, smtEnv{current: pre}).atom)
	}
	params := make(map[string]smtVal, len(feat.Inputs))
	for _, in := range feat.Inputs {
		v, conds := b.declareDomain("in__"+in.Name, in.Domain)
		params[in.Name] = v
		premises = append(premises, conds...)
	}
	preEnv := smtEnv{params: params, pre: pre}
	for _, cl := range feat.Assumptions {
		premises = append(premises, b.lowerExpr(cl.Expr, preEnv).atom)
	}
	for _, cl := range feat.Requirements {
		premises = append(premises, b.lowerExpr(cl.Expr, preEnv).atom)
	}

	var out strings.Builder
	fmt.Fprintf(&out, "; SCON 0.1 QF_LIA admission witness · system=%s · feature=%s · ir=%s\n", sys.Name, feat.Name, sys.ContractIRHash())
	out.WriteString("(set-logic QF_LIA)\n")
	for _, d := range b.decls {
		out.WriteString(d + "\n")
	}
	for _, h := range b.hoisted {
		out.WriteString(h + "\n")
	}
	for _, p := range premises {
		fmt.Fprintf(&out, "(assert %s)\n", p)
	}
	out.WriteString("(check-sat)\n")
	return out.String()
}

// CheckSMT runs a local SMT-LIB2 solver (defaulting to z3 on PATH) on every
// obligation in EmitSMT(sys). Never promotes unknown/missing solver to unsat.
func CheckSMT(ctx context.Context, sys *System, solverPath string) SMTReport {
	rep := SMTReport{
		Status: SMTIncomplete,
		Logic:  "QF_LIA",
	}
	if sys == nil {
		rep.Status = SMTUnsupported
		rep.Reason = "missing system"
		return rep
	}
	rep.SystemName = sys.Name
	rep.ContractIRHash = sys.ContractIRHash()

	plan, err := EmitSMT(sys)
	if err != nil {
		rep.Status = SMTUnsupported
		rep.Reason = err.Error()
		return rep
	}

	if solverPath == "" {
		found, lookErr := exec.LookPath("z3")
		if lookErr != nil {
			rep.Status = SMTIncomplete
			rep.Reason = "z3 solver not found on PATH"
			return rep
		}
		solverPath = found
	}
	rep.Solver = solverPath

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	version := exec.CommandContext(ctx, solverPath, "--version")
	var versionErr bytes.Buffer
	version.Stderr = &versionErr
	verOut, err := version.Output()
	if err != nil {
		rep.Status = SMTIncomplete
		rep.Reason = fmt.Sprintf("solver version check failed: %v", err)
		return rep
	}
	rep.SolverVersion = strings.TrimSpace(string(verOut))
	if versionErr.Len() > 0 || rep.SolverVersion == "" || strings.ContainsAny(rep.SolverVersion, "\n\r") {
		rep.Reason = "unexpected solver version response"
		return rep
	}

	hasCounterexample := false
	hasIncomplete := false
	hasVacuous := false

	for _, ob := range plan.Obligations {
		res := SMTObligationResult{
			Name:    ob.Name,
			Kind:    ob.Kind,
			Feature: ob.Feature,
		}
		status, body, runErr := runSMTSolver(ctx, solverPath, ob.Script)
		res.SolverStatus = status
		switch {
		case runErr != nil:
			res.SolverStatus = "error"
			res.Diagnostic = runErr.Error()
			hasIncomplete = true
		case status == "unknown":
			res.Diagnostic = "solver returned unknown"
			hasIncomplete = true
		case ob.Kind == "init":
			// The initial tuple is closed. Cross-check both solver answers
			// before trusting the base case of induction.
			init := sys.Init()
			if init.OK != (status == "unsat") {
				hasIncomplete = true
				res.Diagnostic = "initialization query disagrees with evaluator"
			} else if !init.OK {
				hasCounterexample = true
				res.ReplayedKey = init.Phase + "." + init.Target
			}
		case ob.Kind == "witness" && status == "unsat":
			hasVacuous = true
			res.Diagnostic = "no invariant state admits feature " + ob.Feature
		case status == "sat":
			key, ok := replaySMTModel(sys, ob, body)
			if !ok {
				res.Diagnostic = "missing, malformed or unconfirmed solver witness"
				hasIncomplete = true
			} else if ob.Kind == "inductive" {
				hasCounterexample = true
				res.ReplayedKey = key
			}
		}
		rep.Results = append(rep.Results, res)
	}

	switch {
	case hasCounterexample:
		rep.Status = SMTInductiveCounterexample
		rep.Reason = "inductive safety obligation has a counterexample (check reachability separately)"
	case hasIncomplete:
		rep.Status = SMTIncomplete
		rep.Reason = "one or more obligations returned unknown or errored"
	case hasVacuous:
		rep.Status = SMTIncomplete
		rep.Reason = "one or more features have no admissible invariant state"
	default:
		rep.Status = SMTSymbolicUnsat
	}
	return rep
}

// Only query source variables. Generated auxiliaries are recomputed by Step.
func smtVariables(script string) []string {
	var names []string
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(line, "(declare-const ") {
			name := strings.Fields(line)[1]
			if !strings.HasPrefix(name, "__") {
				names = append(names, name)
			}
		}
	}
	return names
}

func runSMTSolver(ctx context.Context, solverPath, script string) (string, string, error) {
	run := func(input string) (string, error) {
		cmd := exec.CommandContext(ctx, solverPath, "-in")
		cmd.Stdin = strings.NewReader(input)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err != nil || stderr.Len() != 0 {
			return "", fmt.Errorf("solver failed (%v): %.512s %.512s", err, stderr.String(), stdout.String())
		}
		return strings.TrimSpace(stdout.String()), nil
	}
	status, err := run(script)
	if err != nil {
		return "error", "", err
	}
	switch status {
	case "unknown", "unsat":
		return status, "", nil
	case "sat":
		names := smtVariables(script)
		if len(names) == 0 {
			return status, "()", nil
		}
		// Use a fresh process only after sat. Require the second result to
		// agree before consuming a single, complete get-value response.
		output, err := run(script + "(get-value (" + strings.Join(names, " ") + "))\n")
		if err != nil {
			return "error", "", err
		}
		first, body, found := strings.Cut(output, "\n")
		if !found || strings.TrimSpace(first) != "sat" {
			return "error", "", fmt.Errorf("inconsistent solver model response: %.256s", output)
		}
		return status, body, nil
	default:
		return "error", "", fmt.Errorf("unexpected solver response: %.256s", status)
	}
}

func replaySMTModel(sys *System, ob SMTObligation, body string) (string, bool) {
	feat, ok := sys.featureMap[ob.Feature]
	if !ok {
		return "", false
	}
	raw, ok := parseSMTValues(body, smtVariables(ob.Script))
	if !ok {
		return "", false
	}
	pre := make(State, len(sys.States))
	for _, st := range sys.States {
		v, ok := decodeSMTVal(sys, "pre__"+st.Name, st.Domain, raw)
		if !ok {
			return "", false
		}
		pre[st.Name] = v
	}
	if phase, _ := sys.ValidateState(pre); phase != "" {
		return "", false
	}
	inputs := make(map[string]Value, len(feat.Inputs))
	for _, in := range feat.Inputs {
		v, ok := decodeSMTVal(sys, "in__"+in.Name, in.Domain, raw)
		if !ok {
			return "", false
		}
		inputs[in.Name] = v
	}
	if ob.Kind == "witness" {
		_, early := sys.checkAdmission(feat.Name, pre, inputs)
		return "", early == nil
	}
	out := sys.Step(feat.Name, pre, inputs)
	return out.FailureKey(), out.Status == StatusViolates
}

// Accept only the exact ordered get-value response for Bool/Int constants.
// An empty assignment is valid only for a stateless nullary query.
func parseSMTValues(body string, names []string) (map[string]string, bool) {
	tokens := smtTokens(body)
	take := func(want string) bool {
		if len(tokens) == 0 || tokens[0] != want {
			return false
		}
		tokens = tokens[1:]
		return true
	}
	if !take("(") {
		return nil, false
	}
	out := make(map[string]string, len(names))
	for _, name := range names {
		if !take("(") || !take(name) || len(tokens) == 0 {
			return nil, false
		}
		if _, dup := out[name]; dup {
			return nil, false
		}
		neg := take("(")
		if neg && (!take("-") || len(tokens) == 0) {
			return nil, false
		}
		value := tokens[0]
		tokens = tokens[1:]
		if neg {
			if !take(")") {
				return nil, false
			}
			value = "-" + value
		} else if strings.HasPrefix(value, "-") {
			return nil, false
		}
		if !take(")") || (value != "true" && value != "false" && !isCanonicalDecimal(value)) {
			return nil, false
		}
		out[name] = value
	}
	return out, take(")") && len(tokens) == 0
}

func smtTokens(s string) []string {
	var toks []string
	i := 0
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c == '(' || c == ')' {
			toks = append(toks, string(c))
			i++
			continue
		}
		start := i
		for i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '\n' && s[i] != '\r' && s[i] != '(' && s[i] != ')' {
			i++
		}
		toks = append(toks, s[start:i])
	}
	return toks
}

func decodeSMTVal(sys *System, prefix string, dom Domain, raw map[string]string) (Value, bool) {
	switch dom.Kind {
	case "boolean":
		s, ok := raw[prefix]
		if !ok || (s != "true" && s != "false") {
			return Value{}, false
		}
		return BoolValue(s == "true"), true
	case "interval":
		s, ok := raw[prefix]
		if !ok {
			return Value{}, false
		}
		n, ok := new(big.Int).SetString(s, 10)
		if !ok {
			return Value{}, false
		}
		return BigIntValue(n), true
	case "named":
		if _, isEnum := sys.enums[dom.Name]; isEnum {
			var cases []string
			for _, td := range sys.Types {
				if td.Kind == "enum" && td.Name == dom.Name {
					cases = td.Cases
					break
				}
			}
			s, ok := raw[prefix]
			if !ok {
				return Value{}, false
			}
			n, ok := new(big.Int).SetString(s, 10)
			if !ok || !n.IsInt64() {
				return Value{}, false
			}
			idx := int(n.Int64())
			if idx < 0 || idx >= len(cases) {
				return Value{}, false
			}
			return EnumValue(dom.Name, cases[idx]), true
		}
		rec, isRec := sys.records[dom.Name]
		if !isRec {
			return Value{}, false
		}
		fields := make(map[string]Value, len(rec.Fields))
		for _, f := range rec.Fields {
			fv, ok := decodeSMTVal(sys, prefix+"."+f.Name, f.Domain, raw)
			if !ok {
				return Value{}, false
			}
			fields[f.Name] = fv
		}
		return RecordValue(dom.Name, fields), true
	}
	return Value{}, false
}
