package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	// LeanVersion is the pinned Lean 4 release matching lean-toolchain.
	LeanVersion = "4.19.0"
	// LeanToolchain is the exact toolchain identifier in lean-toolchain.
	LeanToolchain = "leanprover/lean4:v" + LeanVersion
	// LeanGenerator identifies the native SCON 0.1 Lean 4 emitter.
	LeanGenerator = "scon-native-lean4/0.2"
)

// LeanObligation describes one generated theorem obligation in the Lean model.
type LeanObligation struct {
	Name      string // e.g., "init_fits", "ensures_move_credit"
	Phase     string // "init", "range", "frame", "ensures", "step", "invariant"
	Feature   string // empty for init theorems
	Property  string
	Statement string
	Status    string   // "Generated", "Proved", "Unproved"
	Axioms    []string // populated only after clean kernel check
}

// LeanPlan contains generated Lean 4 source and its named obligations.
// Generating a plan establishes nothing about theorem truth until checked by Lean.
type LeanPlan struct {
	SystemName     string
	ContractIRHash string
	SourceSHA256   string
	Generator      string
	Toolchain      string
	LeanSource     string
	LeanSourceHash string
	Obligations    []LeanObligation
}

// LeanStatus classifies a native Lean 4 verification attempt.
type LeanStatus string

const (
	LeanChecked     LeanStatus = "Checked"
	LeanUnproved    LeanStatus = "Unproved"
	LeanIncomplete  LeanStatus = "Incomplete"
	LeanUnsupported LeanStatus = "Unsupported"
)

// LeanReport summarizes a kernel check of a generated LeanPlan.
type LeanReport struct {
	FeatureWitnesses map[string]int
	Status           LeanStatus
	Reason           string
	SystemName       string
	ContractIRHash   string
	Generator        string
	Toolchain        string
	LeanVersion      string
	LeanSourceHash   string
	Obligations      []LeanObligation
	Diagnostic       string
}

// EmitLean deterministically lowers a validated reference-model System into
// auditable Lean 4.19.0 source with named inductive safety theorems.
// It does not invoke Lean; all obligations start with Status "Generated".
func EmitLean(sys *System) (*LeanPlan, error) {
	if sys == nil {
		return nil, errors.New("missing system")
	}
	for _, f := range sys.Features {
		if f.Relation {
			return nil, fmt.Errorf("behavioral relation feature %q requires separate feasibility/refinement obligations", f.Name)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, `import Std

-- %s · system %s
-- contract_ir_hash: %s
-- source_sha256:    %s
-- Note: Generated obligations require Lean kernel checking before claiming truth.
namespace SCON

def contractIRHash : String := %q
def sourceSHA256 : String := %q

-- Exact mathematical floor division for strictly positive literal divisor d > 0:
-- d * (divFloor a d) <= a < d * (divFloor a d + 1).
def divFloor (a d : Int) : Int := a / d

`, LeanGenerator, sys.Name, sys.ContractIRHash(), sys.SourceSHA, sys.ContractIRHash(), sys.SourceSHA)

	// Emit nominal enums and flat records.
	// Flat records may depend on any enum, regardless of ASCII order.
	for _, kind := range []string{"enum", "record"} {
		for _, td := range sys.Types {
			if td.Kind != kind {
				continue
			}
			if td.Kind == "enum" {
				fmt.Fprintf(&b, "inductive Ty_%s where\n", td.Name)
				for _, c := range td.Cases {
					fmt.Fprintf(&b, "  | case_%s\n", c)
				}
				b.WriteString("  deriving DecidableEq, Repr\n\n")
			} else {
				fmt.Fprintf(&b, "structure Ty_%s where\n", td.Name)
				for _, f := range td.Fields {
					fmt.Fprintf(&b, "  fld_%s : %s\n", f.Name, leanCarrier(f.Carrier))
				}
				b.WriteString("  deriving DecidableEq, Repr\n\n")
				fmt.Fprintf(&b, "def recordFits_%s (_r : Ty_%s) : Prop :=\n  %s\n\n",
					td.Name, td.Name, leanRecordFits(sys, "_r", td))
			}
		}

	}

	// Emit local closed pure rules in topological / declaration order.
	for _, r := range topoRules(sys) {
		var formals []string
		for _, fm := range r.Formals {
			formals = append(formals, fmt.Sprintf("(%s : %s)", "_arg_"+fm.Name, leanCarrier(fm.Carrier)))
		}
		fmt.Fprintf(&b, "def rule_%s %s : %s :=\n  %s\n\n",
			r.Name, strings.Join(formals, " "), leanCarrier(r.ReturnCar),
			leanExprVal(r.Body, leanEnv{}))
	}

	// Emit State structure (or Unit for stateless systems).
	hasState := len(sys.States) > 0
	if hasState {
		b.WriteString("structure State where\n")
		for _, st := range sys.States {
			fmt.Fprintf(&b, "  fld_%s : %s\n", st.Name, leanCarrier(st.Carrier))
		}
		b.WriteString("  deriving DecidableEq, Repr\n\n")

		var initFields []string
		var fitConds []string
		for _, st := range sys.States {
			initFields = append(initFields, fmt.Sprintf("fld_%s := %s", st.Name, leanExprVal(st.Init, leanEnv{})))
			fitConds = append(fitConds, leanDomainFits(sys, "_s.fld_"+st.Name, st.Domain)...)
		}
		fmt.Fprintf(&b, "def initState : State := { %s }\n\n", strings.Join(initFields, ", "))
		fmt.Fprintf(&b, "def stateFits (_s : State) : Prop :=\n  %s\n\n", leanAnd(fitConds))
	} else {
		b.WriteString("abbrev State := Unit\ndef initState : State := ()\ndef stateFits (_s : State) : Prop := True\n\n")
	}

	// State invariants V(s) and step invariants W(pre, post).
	var invTerms []string
	for _, inv := range sys.Invariants {
		invTerms = append(invTerms, leanExprProp(inv.Expr, leanEnv{currentVar: "_s"}))
	}
	fmt.Fprintf(&b, "def stateInv (_s : State) : Prop :=\n  %s\n\n", leanAnd(invTerms))

	var stepTerms []string
	for _, st := range sys.Steps {
		stepTerms = append(stepTerms, leanExprProp(st.Expr, leanEnv{preVar: "_pre", postVar: "_post"}))
	}
	if len(stepTerms) == 0 {
		b.WriteString("def stepInv (_pre _post : State) : Prop := True\n\n")
	} else {
		fmt.Fprintf(&b, "def stepInv (_pre _post : State) : Prop :=\n  %s\n\n", leanAnd(stepTerms))
	}

	var goals []LeanObligation
	simpNames := []string{"divFloor", "stateFits", "stateInv", "stepInv", "initState"}
	for _, td := range sys.Types {
		if td.Kind == "record" {
			simpNames = append(simpNames, "recordFits_"+td.Name)
		}
	}
	for _, r := range sys.Rules {
		simpNames = append(simpNames, "rule_"+r.Name)
	}

	// Initialization obligations.
	addGoal := func(name, phase, featName, prop, stmt, proof string) {
		goals = append(goals, LeanObligation{
			Name:      name,
			Phase:     phase,
			Feature:   featName,
			Property:  prop,
			Statement: stmt,
			Status:    "Generated",
		})
		fmt.Fprintf(&b, "theorem %s %s := by\n%s\n#print axioms SCON.%s\n\n", name, stmt, proof, name)
	}

	baseSimp := strings.Join(simpNames, ", ")
	autoProof := fmt.Sprintf("  simp [%s] at *\n  repeat' first | trivial | split at * | omega | simp_all | decide", baseSimp)

	addGoal("init_fits", "init", "", "state_bounds", ": stateFits initState", autoProof)
	for _, inv := range sys.Invariants {
		stmt := fmt.Sprintf(": %s", leanExprProp(inv.Expr, leanEnv{currentVar: "initState"}))
		addGoal("init_inv_"+inv.Label, "init", "", inv.Label, stmt, autoProof)
	}

	// Per-feature definitions and inductive obligations.
	for _, feat := range sys.Features {
		var binders []string
		var argNames []string
		binders = append(binders, "(_pre : State)")
		argNames = append(argNames, "_pre")
		var inFits []string
		for _, in := range feat.Inputs {
			binders = append(binders, fmt.Sprintf("(%s : %s)", "_arg_"+in.Name, leanCarrier(in.Carrier)))
			argNames = append(argNames, "_arg_"+in.Name)
			inFits = append(inFits, leanDomainFits(sys, "_arg_"+in.Name, in.Domain)...)
		}
		binderStr := strings.Join(binders, " ")
		argStr := strings.Join(argNames, " ")

		// Admitted predicate D_f(pre, x).
		admitTerms := []string{"stateFits _pre", "stateInv _pre"}
		admitTerms = append(admitTerms, inFits...)
		preEnv := leanEnv{preVar: "_pre"}
		for _, cl := range feat.Assumptions {
			admitTerms = append(admitTerms, leanExprProp(cl.Expr, preEnv))
		}
		for _, cl := range feat.Requirements {
			admitTerms = append(admitTerms, leanExprProp(cl.Expr, preEnv))
		}
		fmt.Fprintf(&b, "def admitted_%s %s : Prop :=\n  %s\n\n", feat.Name, binderStr, leanAnd(admitTerms))

		// Next state function.
		if hasState {
			nextMap := make(map[string]string, len(sys.States))
			for _, u := range feat.Unchanged {
				nextMap[u] = "_pre.fld_" + u
			}
			for _, ne := range feat.NextFields {
				nextMap[ne.Name] = leanExprVal(ne.Expr, preEnv)
			}
			var fields []string
			for _, st := range sys.States {
				fields = append(fields, fmt.Sprintf("fld_%s := %s", st.Name, nextMap[st.Name]))
			}
			fmt.Fprintf(&b, "def next_%s %s : State := { %s }\n\n", feat.Name, binderStr, strings.Join(fields, ", "))
		} else {
			fmt.Fprintf(&b, "def next_%s %s : State := ()\n\n", feat.Name, binderStr)
		}

		// Result function (if non-Unit).
		resCall := ""
		featSimp := append(append([]string(nil), simpNames...), "admitted_"+feat.Name, "next_"+feat.Name)
		if feat.Output != nil {
			fmt.Fprintf(&b, "def result_%s %s : %s :=\n  %s\n\n",
				feat.Name, binderStr, leanCarrier(feat.ResultCarrier), leanExprVal(feat.Output, preEnv))
			resCall = fmt.Sprintf("(result_%s %s)", feat.Name, argStr)
			featSimp = append(featSimp, "result_"+feat.Name)
		}

		nextCall := fmt.Sprintf("(next_%s %s)", feat.Name, argStr)
		fProof := fmt.Sprintf("  simp [%s] at *\n  repeat' first | trivial | split at * | omega | simp_all | decide", strings.Join(featSimp, ", "))
		premiseSig := fmt.Sprintf("%s (_h : admitted_%s %s)", binderStr, feat.Name, argStr)

		// Range obligations.
		if hasState {
			addGoal("fits_state_"+feat.Name, "range", feat.Name, "state",
				fmt.Sprintf("%s : stateFits %s", premiseSig, nextCall), fProof)
		}
		if feat.Output != nil {
			resConds := leanDomainFits(sys, resCall, feat.ResultDomain)
			addGoal("fits_result_"+feat.Name, "range", feat.Name, "result",
				fmt.Sprintf("%s : %s", premiseSig, leanAnd(resConds)), fProof)
		}

		// Frame obligations for unchanged fields.
		for _, u := range feat.Unchanged {
			addGoal("frame_"+leanProperty(feat.Name, u), "frame", feat.Name, u,
				fmt.Sprintf("%s : %s.fld_%s = _pre.fld_%s", premiseSig, nextCall, u, u), fProof)
		}

		// Postcondition obligations.
		postEnv := leanEnv{preVar: "_pre", postVar: nextCall, resultExpr: resCall}
		for _, cl := range feat.Postconditions {
			addGoal("ensures_"+leanProperty(feat.Name, cl.Label), "ensures", feat.Name, cl.Label,
				fmt.Sprintf("%s : %s", premiseSig, leanExprProp(cl.Expr, postEnv)), fProof)
		}

		// Shared step invariants W(pre, post).
		for _, cl := range sys.Steps {
			addGoal("step_"+leanProperty(feat.Name, cl.Label), "step", feat.Name, cl.Label,
				fmt.Sprintf("%s : %s", premiseSig, leanExprProp(cl.Expr, leanEnv{preVar: "_pre", postVar: nextCall})), fProof)
		}

		// Successor state invariants V(post).
		for _, inv := range sys.Invariants {
			addGoal("invariant_"+leanProperty(feat.Name, inv.Label), "invariant", feat.Name, inv.Label,
				fmt.Sprintf("%s : %s", premiseSig, leanExprProp(inv.Expr, leanEnv{currentVar: nextCall})), fProof)
		}
	}

	b.WriteString("end SCON\n")
	src := b.String()
	sum := sha256.Sum256([]byte(src))
	return &LeanPlan{
		SystemName:     sys.Name,
		ContractIRHash: sys.ContractIRHash(),
		SourceSHA256:   sys.SourceSHA,
		Generator:      LeanGenerator,
		Toolchain:      LeanToolchain,
		LeanSource:     src,
		LeanSourceHash: hex.EncodeToString(sum[:]),
		Obligations:    goals,
	}, nil
}

// CheckLean invokes the pinned Lean 4.19.0 kernel on EmitLean(sys) using
// plain-text diagnostics (zero JSON) and enforces the standard axiom whitelist.
func CheckLean(ctx context.Context, sys *System, leanPath string) LeanReport {
	rep := LeanReport{
		Status:    LeanIncomplete,
		Generator: LeanGenerator,
		Toolchain: LeanToolchain,
	}
	if sys == nil {
		rep.Status = LeanUnsupported
		rep.Reason = "missing system"
		return rep
	}
	rep.SystemName = sys.Name
	rep.ContractIRHash = sys.ContractIRHash()

	plan, err := EmitLean(sys)
	if err != nil {
		rep.Status = LeanUnsupported
		rep.Reason = err.Error()
		return rep
	}
	rep.LeanSourceHash = plan.LeanSourceHash
	rep.Obligations = plan.Obligations

	if leanPath == "" {
		found, err := findPinnedLean()
		if err != nil {
			rep.Status = LeanIncomplete
			rep.Reason = err.Error()
			return rep
		}
		leanPath = found
	}

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	version := exec.CommandContext(ctx, leanPath, "--version")
	var versionErr bytes.Buffer
	version.Stderr = &versionErr
	verOut, err := version.Output()
	if err != nil {
		rep.Status = LeanIncomplete
		rep.Reason = fmt.Sprintf("lean --version failed: %v", err)
		return rep
	}
	rep.LeanVersion = strings.TrimSpace(string(verOut))
	if versionErr.Len() > 0 || strings.ContainsAny(rep.LeanVersion, "\n\r") || !strings.HasPrefix(rep.LeanVersion, "Lean (version "+LeanVersion+",") {
		rep.Status = LeanIncomplete
		rep.Reason = fmt.Sprintf("expected %s, got %s", LeanToolchain, rep.LeanVersion)
		return rep
	}

	tmpDir, err := os.MkdirTemp("", "scon-native-lean-*")
	if err != nil {
		rep.Status = LeanIncomplete
		rep.Reason = err.Error()
		return rep
	}
	defer os.RemoveAll(tmpDir)

	leanFile := filepath.Join(tmpDir, "Model.lean")
	if err := os.WriteFile(leanFile, []byte(plan.LeanSource), 0o600); err != nil {
		rep.Status = LeanIncomplete
		rep.Reason = err.Error()
		return rep
	}

	cmd := exec.CommandContext(ctx, leanPath, "-DwarningAsError=true", "-DmaxHeartbeats=400000", leanFile)
	cmd.Dir = tmpDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		rep.Status = LeanIncomplete
		rep.Reason = ctx.Err().Error()
		return rep
	}

	accepted, inventoryErr := leanInventory(stdout.String(), plan.Obligations)
	if runErr != nil || stderr.Len() != 0 || inventoryErr != nil {
		rep.Diagnostic = strings.ReplaceAll(strings.TrimSpace(stdout.String()+"\n"+stderr.String()), leanFile, "Model.lean")
		// An incomplete inventory leaves the obligations open, even on exit 0.
		switch {
		case runErr != nil:
			rep.Status = LeanUnproved
			rep.Reason = "Lean kernel check failed"
			for i := range rep.Obligations {
				rep.Obligations[i].Status = "Unproved"
			}
		case stderr.Len() != 0:
			rep.Reason = "unexpected Lean stderr"
		default:
			rep.Reason = inventoryErr.Error()
		}
		return rep
	}
	for i := range rep.Obligations {
		ob := &rep.Obligations[i]
		ob.Status = "Proved"
		ob.Axioms = accepted[ob.Name]
	}
	// The kernel checks conditional safety. Establish non-vacuity separately
	// with a bounded search for reachable admissions in the native evaluator.
	coverage := sys.explore(VerifyLimits{MaxStates: 4096, MaxRequests: 10000}, true)
	rep.FeatureWitnesses = coverage.FeatureWitnesses
	if coverage.Status != admissionsFound {
		rep.Status = LeanIncomplete
		rep.Reason = "reachable admission check: " + coverage.Reason
		return rep
	}
	rep.Status = LeanChecked
	return rep
}

func leanInventory(stdout string, obligations []LeanObligation) (map[string][]string, error) {
	expected := make(map[string]bool)
	for _, ob := range obligations {
		if expected[ob.Name] {
			return nil, fmt.Errorf("duplicate obligation %s", ob.Name)
		}
		expected[ob.Name] = true
	}
	accepted := make(map[string][]string)
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		rest, ok := strings.CutPrefix(line, "'SCON.")
		name, detail, found := strings.Cut(rest, "' ")
		deps, allowed := parseLeanAxioms(detail)
		if !ok || !found || !expected[name] || !allowed {
			return nil, fmt.Errorf("unexpected Lean axiom report: %q", line)
		}
		delete(expected, name)
		accepted[name] = deps
	}
	if len(expected) != 0 {
		return nil, errors.New("missing Lean axiom report")
	}
	return accepted, nil
}

func findPinnedLean() (string, error) {
	home := os.Getenv("ELAN_HOME")
	if home == "" {
		if dir, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(dir, ".elan")
		}
	}
	if home != "" && filepath.IsAbs(home) {
		p := filepath.Join(home, "toolchains", "leanprover--lean4---v"+LeanVersion, "bin", "lean")
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p, nil
		}
	}
	p, err := exec.LookPath("lean")
	if err != nil {
		return "", fmt.Errorf("install %s or put lean on PATH", LeanToolchain)
	}
	return p, nil
}

func parseLeanAxioms(detail string) ([]string, bool) {
	if detail == "does not depend on any axioms" {
		return []string{}, true
	}
	body, ok := strings.CutPrefix(detail, "depends on axioms: [")
	if !ok || !strings.HasSuffix(body, "]") {
		return nil, false
	}
	parts := strings.Split(strings.TrimSuffix(body, "]"), ", ")
	seen := map[string]bool{}
	for _, ax := range parts {
		if seen[ax] {
			return nil, false
		}
		seen[ax] = true
		switch ax {
		case "propext", "Quot.sound", "Classical.choice":
		default:
			return nil, false
		}
	}
	return parts, true
}

// Source names start with letters. A numeric length prefix keeps compound
// theorem names injective even when either component contains underscores.
func leanProperty(feature, label string) string {
	if strings.Contains(feature, "_") || strings.Contains(label, "_") {
		return fmt.Sprintf("%d_%s_%s", len(feature), feature, label)
	}
	return feature + "_" + label
}

func leanCarrier(c Carrier) string {
	switch c.Kind {
	case "Bool":
		return "Bool"
	case "Int":
		return "Int"
	case "Enum", "Record":
		return "Ty_" + c.Name
	case "Unit":
		return "Unit"
	default:
		panic("unsupported carrier in Lean: " + c.Kind)
	}
}

func leanInt(v *big.Int) string {
	if v.Sign() < 0 {
		return fmt.Sprintf("((%s) : Int)", v.String())
	}
	return fmt.Sprintf("(%s : Int)", v.String())
}

func leanAnd(terms []string) string {
	if len(terms) == 0 {
		return "True"
	}
	if len(terms) == 1 {
		return terms[0]
	}
	return "(" + strings.Join(terms, " ∧ ") + ")"
}

func leanDomainFits(sys *System, target string, dom Domain) []string {
	switch dom.Kind {
	case "boolean", "unit":
		return nil
	case "interval":
		return []string{fmt.Sprintf("(%s ≤ %s ∧ %s ≤ %s)", leanInt(dom.Lo), target, target, leanInt(dom.Hi))}
	case "named":
		if _, isEnum := sys.enums[dom.Name]; isEnum {
			return nil
		}
		return []string{fmt.Sprintf("(recordFits_%s %s)", dom.Name, target)}
	default:
		return nil
	}
}

func leanRecordFits(sys *System, target string, rec TypeDecl) string {
	var conds []string
	for _, f := range rec.Fields {
		conds = append(conds, leanDomainFits(sys, target+".fld_"+f.Name, f.Domain)...)
	}
	return leanAnd(conds)
}

type leanEnv struct {
	currentVar string
	preVar     string
	postVar    string
	resultExpr string
}

// leanExpr emits a Boolean-valued expression as Lean Bool (value level) and
// wraps top-level predicates with "= true" where Prop is expected.
func leanExprVal(e Expr, env leanEnv) string {
	switch node := e.(type) {
	case *IntLit:
		return leanInt(node.Value)
	case *BoolLit:
		if node.Value {
			return "true"
		}
		return "false"
	case *EnumVal:
		return "Ty_" + node.TypeName + ".case_" + node.CaseName
	case *RefExpr:
		switch node.Kind {
		case "param":
			return "_arg_" + node.Name
		case "current":
			return env.currentVar + ".fld_" + node.Name
		case "pre":
			return env.preVar + ".fld_" + node.Name
		case "post":
			return env.postVar + ".fld_" + node.Name
		case "result":
			return env.resultExpr
		}
	case *ConstructExpr:
		var fields []string
		for _, ent := range node.Entries {
			fields = append(fields, fmt.Sprintf("fld_%s := %s", ent.Name, leanExprVal(ent.Expr, env)))
		}
		return fmt.Sprintf("({ %s } : Ty_%s)", strings.Join(fields, ", "), node.TypeName)
	case *ProjectExpr:
		return fmt.Sprintf("(%s).fld_%s", leanExprVal(node.Target, env), node.Field)
	case *CallExpr:
		var args []string
		for _, a := range node.Args {
			args = append(args, "("+leanExprVal(a, env)+")")
		}
		if len(args) == 0 {
			return "SCON.rule_" + node.RuleName
		}
		return fmt.Sprintf("(SCON.rule_%s %s)", node.RuleName, strings.Join(args, " "))
	case *UnaryExpr:
		return fmt.Sprintf("(!(%s))", leanExprVal(node.Arg, env))
	case *MulConstExpr:
		return fmt.Sprintf("(%s * %s)", leanInt(node.Coeff), leanExprVal(node.Arg, env))
	case *DivFloorExpr:
		return fmt.Sprintf("(divFloor %s %s)", leanExprVal(node.Dividend, env), leanInt(node.Divisor))
	case *IfExpr:
		return fmt.Sprintf("(if %s then %s else %s)",
			leanExprProp(node.Cond, env), leanExprVal(node.Yes, env), leanExprVal(node.No, env))
	case *BinaryExpr:
		l := leanExprVal(node.Left, env)
		r := leanExprVal(node.Right, env)
		switch node.Op {
		case "add":
			return fmt.Sprintf("(%s + %s)", l, r)
		case "sub":
			return fmt.Sprintf("(%s - %s)", l, r)
		case "and":
			return fmt.Sprintf("(%s && %s)", l, r)
		case "or":
			return fmt.Sprintf("(%s || %s)", l, r)
		case "eq":
			return fmt.Sprintf("(decide (%s = %s))", l, r)
		case "lt":
			return fmt.Sprintf("(decide (%s < %s))", l, r)
		case "le":
			return fmt.Sprintf("(decide (%s ≤ %s))", l, r)
		}
	}
	panic("unsupported expr in Lean value lowering")
}

// leanExprProp emits a Bool-carrier Core IR expression cleanly as a Lean Prop
// so `omega` and `simp` operate directly on linear inequalities and equalities.
func leanExprProp(e Expr, env leanEnv) string {
	switch node := e.(type) {
	case *BoolLit:
		if node.Value {
			return "True"
		}
		return "False"
	case *UnaryExpr:
		return fmt.Sprintf("(¬ %s)", leanExprProp(node.Arg, env))
	case *IfExpr:
		if node.Carrier().Kind == "Bool" {
			return fmt.Sprintf("(if %s then %s else %s)",
				leanExprProp(node.Cond, env), leanExprProp(node.Yes, env), leanExprProp(node.No, env))
		}
	case *BinaryExpr:
		switch node.Op {
		case "and":
			return fmt.Sprintf("(%s ∧ %s)", leanExprProp(node.Left, env), leanExprProp(node.Right, env))
		case "or":
			return fmt.Sprintf("(%s ∨ %s)", leanExprProp(node.Left, env), leanExprProp(node.Right, env))
		case "lt":
			return fmt.Sprintf("(%s < %s)", leanExprVal(node.Left, env), leanExprVal(node.Right, env))
		case "le":
			return fmt.Sprintf("(%s ≤ %s)", leanExprVal(node.Left, env), leanExprVal(node.Right, env))
		case "eq":
			if node.Left.Carrier().Kind == "Bool" {
				return fmt.Sprintf("(%s ↔ %s)", leanExprProp(node.Left, env), leanExprProp(node.Right, env))
			}
			return fmt.Sprintf("(%s = %s)", leanExprVal(node.Left, env), leanExprVal(node.Right, env))
		}
	}
	return fmt.Sprintf("(%s = true)", leanExprVal(e, env))
}

func topoRules(sys *System) []RuleDecl {
	visited := make(map[string]bool, len(sys.Rules))
	var out []RuleDecl
	var deps func(e Expr)
	var visit func(name string)
	deps = func(e Expr) {
		switch node := e.(type) {
		case *CallExpr:
			visit(node.RuleName)
			for _, a := range node.Args {
				deps(a)
			}
		case *UnaryExpr:
			deps(node.Arg)
		case *BinaryExpr:
			deps(node.Left)
			deps(node.Right)
		case *MulConstExpr:
			deps(node.Arg)
		case *DivFloorExpr:
			deps(node.Dividend)
		case *IfExpr:
			deps(node.Cond)
			deps(node.Yes)
			deps(node.No)
		case *ConstructExpr:
			for _, ent := range node.Entries {
				deps(ent.Expr)
			}
		case *ProjectExpr:
			deps(node.Target)
		}
	}
	visit = func(name string) {
		if visited[name] {
			return
		}
		visited[name] = true
		r := sys.ruleMap[name]
		deps(r.Body)
		out = append(out, r)
	}
	for _, r := range sys.Rules {
		visit(r.Name)
	}
	return out
}
