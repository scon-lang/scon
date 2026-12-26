package core

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
)

// Value represents an exact runtime value in the SCON 0.1 semantics.
type Value struct {
	Kind     string // "Unit", "Bool", "Int", "Enum", "Record"
	Bool     bool
	Int      *big.Int
	TypeName string           // nominal name for Enum or Record
	CaseName string           // case name for Enum
	Fields   map[string]Value // field map for Record
}

// UnitValue returns the singleton Unit value.
func UnitValue() Value { return Value{Kind: "Unit"} }

// BoolValue constructs a Bool Value.
func BoolValue(b bool) Value { return Value{Kind: "Bool", Bool: b} }

// IntValue constructs an exact Int Value from an int64.
func IntValue(n int64) Value { return Value{Kind: "Int", Int: big.NewInt(n)} }

// BigIntValue constructs an exact Int Value from a *big.Int copy.
func BigIntValue(n *big.Int) Value { return Value{Kind: "Int", Int: new(big.Int).Set(n)} }

// EnumValue constructs a nominal Enum Value.
func EnumValue(typeName, caseName string) Value {
	return Value{Kind: "Enum", TypeName: typeName, CaseName: caseName}
}

// RecordValue constructs a nominal Record Value.
func RecordValue(typeName string, fields map[string]Value) Value {
	cp := make(map[string]Value, len(fields))
	for k, v := range fields {
		cp[k] = v
	}
	return Value{Kind: "Record", TypeName: typeName, Fields: cp}
}

// Equal tests mathematical and nominal equality of two Values.
func (v Value) Equal(other Value) bool {
	if v.Kind != other.Kind {
		return false
	}
	switch v.Kind {
	case "Unit":
		return true
	case "Bool":
		return v.Bool == other.Bool
	case "Int":
		return v.Int != nil && other.Int != nil && v.Int.Cmp(other.Int) == 0
	case "Enum":
		return v.TypeName == other.TypeName && v.CaseName == other.CaseName
	case "Record":
		if v.TypeName != other.TypeName || len(v.Fields) != len(other.Fields) {
			return false
		}
		for k, fv := range v.Fields {
			ov, ok := other.Fields[k]
			if !ok || !fv.Equal(ov) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// String renders a canonical human-readable representation of a Value.
func (v Value) String() string {
	switch v.Kind {
	case "Unit":
		return "()"
	case "Bool":
		if v.Bool {
			return "true"
		}
		return "false"
	case "Int":
		return v.Int.String()
	case "Enum":
		return v.TypeName + "." + v.CaseName
	case "Record":
		names := make([]string, 0, len(v.Fields))
		for k := range v.Fields {
			names = append(names, k)
		}
		slices.Sort(names)
		parts := make([]string, 0, len(names))
		for _, k := range names {
			parts = append(parts, k+"="+v.Fields[k].String())
		}
		return v.TypeName + "{" + strings.Join(parts, ",") + "}"
	default:
		return "<invalid>"
	}
}

// State is a complete mapping from declared state field names to exact Values.
type State map[string]Value

// Clone returns a shallow copy of the state map.
func (st State) Clone() State {
	out := make(State, len(st))
	for k, v := range st {
		out[k] = v
	}
	return out
}

// Key returns a canonical string key uniquely identifying a state tuple.
func (s *System) StateKey(st State) string {
	var b strings.Builder
	for i, decl := range s.States {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(decl.Name)
		b.WriteByte('=')
		b.WriteString(st[decl.Name].String())
	}
	return b.String()
}

type evalEnv struct {
	sys     *System
	params  map[string]Value
	current State
	pre     State
	post    State
	result  *Value
}

func (env *evalEnv) eval(e Expr) Value {
	switch node := e.(type) {
	case *IntLit:
		return BigIntValue(node.Value)
	case *BoolLit:
		return BoolValue(node.Value)
	case *EnumVal:
		return EnumValue(node.TypeName, node.CaseName)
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
		fields := make(map[string]Value, len(node.Entries))
		for _, ent := range node.Entries {
			fields[ent.Name] = env.eval(ent.Expr)
		}
		return Value{Kind: "Record", TypeName: node.TypeName, Fields: fields}
	case *ProjectExpr:
		rec := env.eval(node.Target)
		return rec.Fields[node.Field]
	case *CallExpr:
		rule := env.sys.ruleMap[node.RuleName]
		args := make(map[string]Value, len(rule.Formals))
		for i, fm := range rule.Formals {
			args[fm.Name] = env.eval(node.Args[i])
		}
		child := &evalEnv{sys: env.sys, params: args}
		return child.eval(rule.Body)
	case *UnaryExpr:
		return BoolValue(!env.eval(node.Arg).Bool)
	case *MulConstExpr:
		a := env.eval(node.Arg).Int
		return Value{Kind: "Int", Int: new(big.Int).Mul(node.Coeff, a)}
	case *DivFloorExpr:
		a := env.eval(node.Dividend).Int
		// big.Int.Div is Euclidean division: for Divisor > 0, d*q <= a < d*(q+1).
		return Value{Kind: "Int", Int: new(big.Int).Div(a, node.Divisor)}
	case *IfExpr:
		if env.eval(node.Cond).Bool {
			return env.eval(node.Yes)
		}
		return env.eval(node.No)
	case *BinaryExpr:
		switch node.Op {
		case "and":
			if !env.eval(node.Left).Bool {
				return BoolValue(false)
			}
			return BoolValue(env.eval(node.Right).Bool)
		case "or":
			if env.eval(node.Left).Bool {
				return BoolValue(true)
			}
			return BoolValue(env.eval(node.Right).Bool)
		case "add":
			l := env.eval(node.Left).Int
			r := env.eval(node.Right).Int
			return Value{Kind: "Int", Int: new(big.Int).Add(l, r)}
		case "sub":
			l := env.eval(node.Left).Int
			r := env.eval(node.Right).Int
			return Value{Kind: "Int", Int: new(big.Int).Sub(l, r)}
		case "eq":
			l := env.eval(node.Left)
			r := env.eval(node.Right)
			return BoolValue(l.Equal(r))
		case "lt":
			l := env.eval(node.Left).Int
			r := env.eval(node.Right).Int
			return BoolValue(l.Cmp(r) < 0)
		case "le":
			l := env.eval(node.Left).Int
			r := env.eval(node.Right).Int
			return BoolValue(l.Cmp(r) <= 0)
		}
	}
	panic("unreachable expression node")
}

// CheckDomain checks carrier shape (first) and interval bounds (second).
// Returns ("", "") on success, or (failureKind, detail) where failureKind is
// "shape" or "range".
func (s *System) checkValueDomain(v Value, dom Domain) (string, string) {
	switch dom.Kind {
	case "unit":
		if v.Kind != "Unit" {
			return "shape", "expected Unit"
		}
		return "", ""
	case "boolean":
		if v.Kind != "Bool" {
			return "shape", "expected Bool"
		}
		return "", ""
	case "interval":
		if v.Kind != "Int" || v.Int == nil {
			return "shape", "expected Int"
		}
		if v.Int.Cmp(dom.Lo) < 0 || v.Int.Cmp(dom.Hi) > 0 {
			return "range", fmt.Sprintf("%s outside [%s..%s]", v.Int.String(), dom.Lo.String(), dom.Hi.String())
		}
		return "", ""
	case "named":
		if cases, isEnum := s.enums[dom.Name]; isEnum {
			if v.Kind != "Enum" || v.TypeName != dom.Name || !cases[v.CaseName] {
				return "shape", "invalid enum value for " + dom.Name
			}
			return "", ""
		}
		rec, isRec := s.records[dom.Name]
		if !isRec {
			return "shape", "unknown type " + dom.Name
		}
		if v.Kind != "Record" || v.TypeName != dom.Name || len(v.Fields) != len(rec.Fields) {
			return "shape", "invalid record shape for " + dom.Name
		}
		// Check all field carriers first, then interval bounds in ASCII order.
		for _, f := range rec.Fields {
			fv, ok := v.Fields[f.Name]
			if !ok {
				return "shape", "missing record field " + f.Name
			}
			kind, msg := s.checkValueDomain(fv, f.Domain)
			if kind == "shape" {
				return "shape", f.Name + ": " + msg
			}
		}
		for _, f := range rec.Fields {
			fv := v.Fields[f.Name]
			kind, msg := s.checkValueDomain(fv, f.Domain)
			if kind == "range" {
				return "range", f.Name + ": " + msg
			}
		}
		return "", ""
	default:
		return "shape", "invalid domain"
	}
}

// InitOutcome records the result of evaluating a system's initializers and base invariants.
type InitOutcome struct {
	OK      bool
	State   State
	Phase   string // "range" or "invariant" on failure
	Target  string // field name or invariant label on failure
	Message string
}

// Init evaluates all state initializers, checks domain membership in ascending
// ASCII field order, and checks state invariants in ascending ASCII label order.
func (s *System) Init() InitOutcome {
	st := make(State, len(s.States))
	env := &evalEnv{sys: s}
	for _, decl := range s.States {
		st[decl.Name] = env.eval(decl.Init)
	}
	for _, decl := range s.States {
		if kind, msg := s.checkValueDomain(st[decl.Name], decl.Domain); kind != "" {
			return InitOutcome{OK: false, Phase: kind, Target: decl.Name, Message: msg}
		}
	}
	invEnv := &evalEnv{sys: s, current: st}
	for _, inv := range s.Invariants {
		if !invEnv.eval(inv.Expr).Bool {
			return InitOutcome{OK: false, Phase: "invariant", Target: inv.Label, Message: "initial state violates invariant"}
		}
	}
	return InitOutcome{OK: true, State: st}
}

// ValidateState verifies that an externally supplied state fits all domains and invariants.
func (s *System) ValidateState(st State) (string, string) {
	if len(st) != len(s.States) {
		return "shape", "state field count mismatch"
	}
	for _, decl := range s.States {
		v, ok := st[decl.Name]
		if !ok {
			return "shape", decl.Name
		}
		if kind, _ := s.checkValueDomain(v, decl.Domain); kind == "shape" {
			return "shape", decl.Name
		}
	}
	for _, decl := range s.States {
		if kind, _ := s.checkValueDomain(st[decl.Name], decl.Domain); kind == "range" {
			return "range", decl.Name
		}
	}
	invEnv := &evalEnv{sys: s, current: st}
	for _, inv := range s.Invariants {
		if !invEnv.eval(inv.Expr).Bool {
			return "invariant", inv.Label
		}
	}
	return "", ""
}

// StepStatus classifies the outcome of a model step or observation judgment.
type StepStatus string

const (
	StatusOK             StepStatus = "Ok"
	StatusConforms       StepStatus = "Conforms"
	StatusExcluded       StepStatus = "Excluded"
	StatusViolates       StepStatus = "Violates"
	StatusOutOfDomain    StepStatus = "OutOfDomain"
	StatusInvalidRequest StepStatus = "InvalidRequest"
	StatusIncomplete     StepStatus = "Incomplete"
	StatusUnsupported    StepStatus = "Unsupported"
)

// StepOutcome records the exact observable outcome of one feature invocation.
type StepOutcome struct {
	Status     StepStatus
	Phase      string // e.g., "assume", "requires", "shape", "range", "frame", "model", "ensures", "step", "invariant"
	Target     string // failed label or field/result target
	Result     Value  // populated on StatusOK
	Successor  State  // updated state on StatusOK, prior state on failure
	Candidate  State  // rejected candidate state for diagnostics (when computed)
	CandResult *Value // rejected candidate result for diagnostics (when computed)
}

// FailureKey returns "<phase>.<target>" (or just "<target>" when Phase is empty).
func (o StepOutcome) FailureKey() string {
	if o.Phase == "" {
		return o.Target
	}
	if o.Target == "" {
		return o.Phase
	}
	return o.Phase + "." + o.Target
}

// Observation supplies an externally observed candidate response and post-state.
// Nil Result or nil Post indicates missing observation telemetry (Incomplete).
type Observation struct {
	Result *Value
	Post   State
}

func (s *System) checkAdmission(featureName string, pre State, inputs map[string]Value) (Feature, *StepOutcome) {
	feat, ok := s.featureMap[featureName]
	if !ok {
		return Feature{}, &StepOutcome{Status: StatusInvalidRequest, Target: featureName, Successor: pre}
	}
	// Phase 1: exact request shape, all carriers, then interval membership in parameter-name order.
	if len(inputs) != len(feat.Inputs) {
		return Feature{}, &StepOutcome{Status: StatusInvalidRequest, Target: featureName, Successor: pre}
	}
	for _, in := range feat.Inputs {
		v, exists := inputs[in.Name]
		if !exists {
			return Feature{}, &StepOutcome{Status: StatusInvalidRequest, Target: in.Name, Successor: pre}
		}
		if kind, _ := s.checkValueDomain(v, in.Domain); kind == "shape" {
			return Feature{}, &StepOutcome{Status: StatusInvalidRequest, Target: in.Name, Successor: pre}
		}
	}
	for _, in := range feat.Inputs {
		if kind, _ := s.checkValueDomain(inputs[in.Name], in.Domain); kind == "range" {
			return Feature{}, &StepOutcome{Status: StatusOutOfDomain, Target: in.Name, Successor: pre}
		}
	}

	// Phase 2: environmental assumptions.
	env := &evalEnv{sys: s, params: inputs, pre: pre}
	for _, cl := range feat.Assumptions {
		if !env.eval(cl.Expr).Bool {
			return feat, &StepOutcome{
				Status:    StatusExcluded,
				Phase:     "assume",
				Target:    cl.Label,
				Successor: pre,
			}
		}
	}

	// Phase 3: caller preconditions.
	for _, cl := range feat.Requirements {
		if !env.eval(cl.Expr).Bool {
			return feat, &StepOutcome{
				Status:    StatusExcluded,
				Phase:     "requires",
				Target:    cl.Label,
				Successor: pre,
			}
		}
	}

	return feat, nil
}

func (s *System) computeModelCandidate(feat Feature, pre State, inputs map[string]Value) (Value, State) {
	env := &evalEnv{sys: s, params: inputs, pre: pre}
	post := make(State, len(s.States))
	for _, u := range feat.Unchanged {
		post[u] = pre[u]
	}
	for _, ne := range feat.NextFields {
		post[ne.Name] = env.eval(ne.Expr)
	}
	res := UnitValue()
	if feat.Output != nil {
		res = env.eval(feat.Output)
	}
	return res, post
}

func (s *System) checkGuarantees(feat Feature, pre State, inputs map[string]Value, candRes Value, candPost State, checkModelEqs bool) *StepOutcome {
	// Phase 5: candidate shape and carriers, then successor field domains, then result domain.
	if len(candPost) != len(s.States) {
		return &StepOutcome{
			Status: StatusViolates, Phase: "shape", Target: "post",
			Successor: pre, Candidate: candPost, CandResult: &candRes,
		}
	}
	for _, st := range s.States {
		v, ok := candPost[st.Name]
		if !ok {
			return &StepOutcome{
				Status: StatusViolates, Phase: "shape", Target: st.Name,
				Successor: pre, Candidate: candPost, CandResult: &candRes,
			}
		}
		if kind, _ := s.checkValueDomain(v, st.Domain); kind == "shape" {
			return &StepOutcome{
				Status: StatusViolates, Phase: "shape", Target: st.Name,
				Successor: pre, Candidate: candPost, CandResult: &candRes,
			}
		}
	}
	if kind, _ := s.checkValueDomain(candRes, feat.ResultDomain); kind == "shape" {
		return &StepOutcome{
			Status: StatusViolates, Phase: "shape", Target: "result",
			Successor: pre, Candidate: candPost, CandResult: &candRes,
		}
	}
	for _, st := range s.States {
		if kind, _ := s.checkValueDomain(candPost[st.Name], st.Domain); kind == "range" {
			return &StepOutcome{
				Status: StatusViolates, Phase: "range", Target: st.Name,
				Successor: pre, Candidate: candPost, CandResult: &candRes,
			}
		}
	}
	if kind, _ := s.checkValueDomain(candRes, feat.ResultDomain); kind == "range" {
		return &StepOutcome{
			Status: StatusViolates, Phase: "range", Target: "result",
			Successor: pre, Candidate: candPost, CandResult: &candRes,
		}
	}

	// Phase 6: unchanged fields by name, then (for model observations) equations.
	for _, u := range feat.Unchanged {
		if !candPost[u].Equal(pre[u]) {
			return &StepOutcome{
				Status: StatusViolates, Phase: "frame", Target: u,
				Successor: pre, Candidate: candPost, CandResult: &candRes,
			}
		}
	}
	if checkModelEqs && !feat.Relation {
		expRes, expPost := s.computeModelCandidate(feat, pre, inputs)
		for _, ne := range feat.NextFields {
			if !candPost[ne.Name].Equal(expPost[ne.Name]) {
				return &StepOutcome{
					Status: StatusViolates, Phase: "model", Target: ne.Name,
					Successor: pre, Candidate: candPost, CandResult: &candRes,
				}
			}
		}
		if feat.Output != nil && !candRes.Equal(expRes) {
			return &StepOutcome{
				Status: StatusViolates, Phase: "model", Target: "result",
				Successor: pre, Candidate: candPost, CandResult: &candRes,
			}
		}
	}

	// Phase 7: postconditions in ascending ASCII label order.
	postEnv := &evalEnv{sys: s, params: inputs, pre: pre, post: candPost}
	if feat.ResultCarrier.Kind != "Unit" {
		r := candRes
		postEnv.result = &r
	}
	for _, cl := range feat.Postconditions {
		if !postEnv.eval(cl.Expr).Bool {
			return &StepOutcome{
				Status: StatusViolates, Phase: "ensures", Target: cl.Label,
				Successor: pre, Candidate: candPost, CandResult: &candRes,
			}
		}
	}

	// Phase 8: shared step invariants W(s, t) in ascending ASCII label order.
	stepEnv := &evalEnv{sys: s, pre: pre, post: candPost}
	for _, cl := range s.Steps {
		if !stepEnv.eval(cl.Expr).Bool {
			return &StepOutcome{
				Status: StatusViolates, Phase: "step", Target: cl.Label,
				Successor: pre, Candidate: candPost, CandResult: &candRes,
			}
		}
	}

	// Phase 9: successor state invariants V(t) in ascending ASCII label order.
	invEnv := &evalEnv{sys: s, current: candPost}
	for _, cl := range s.Invariants {
		if !invEnv.eval(cl.Expr).Bool {
			return &StepOutcome{
				Status: StatusViolates, Phase: "invariant", Target: cl.Label,
				Successor: pre, Candidate: candPost, CandResult: &candRes,
			}
		}
	}

	return nil
}

// Step executes a reference model feature from a valid state and input map.
// Calling Step on a behavioral relation returns StatusUnsupported.
func (s *System) Step(featureName string, pre State, inputs map[string]Value) StepOutcome {
	if pre == nil {
		pre = State{}
	}
	if inputs == nil {
		inputs = map[string]Value{}
	}
	feat, early := s.checkAdmission(featureName, pre, inputs)
	if early != nil {
		return *early
	}
	if feat.Relation {
		return StepOutcome{
			Status:    StatusUnsupported,
			Phase:     "relation",
			Target:    feat.Name,
			Successor: pre,
		}
	}
	candRes, candPost := s.computeModelCandidate(feat, pre, inputs)
	if viol := s.checkGuarantees(feat, pre, inputs, candRes, candPost, false); viol != nil {
		return *viol
	}
	return StepOutcome{
		Status:    StatusOK,
		Result:    candRes,
		Successor: candPost,
	}
}

// Observe judges a concrete observed (result, post) pair against either a
// reference model or a behavioral relation.
func (s *System) Observe(featureName string, pre State, inputs map[string]Value, obs Observation) StepOutcome {
	if pre == nil {
		pre = State{}
	}
	if inputs == nil {
		inputs = map[string]Value{}
	}
	feat, early := s.checkAdmission(featureName, pre, inputs)
	if early != nil {
		return *early
	}
	if obs.Result == nil || obs.Post == nil {
		return StepOutcome{
			Status:    StatusIncomplete,
			Phase:     "observation",
			Target:    feat.Name,
			Successor: pre,
		}
	}
	if viol := s.checkGuarantees(feat, pre, inputs, *obs.Result, obs.Post, !feat.Relation); viol != nil {
		return *viol
	}
	return StepOutcome{
		Status:    StatusConforms,
		Result:    *obs.Result,
		Successor: obs.Post,
	}
}
