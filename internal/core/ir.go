package core

import (
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"slices"
	"strings"
)

const (
	// CoreVersion is the SCON 0.1 native language version.
	CoreVersion = "0.1"
	// DomainTagCore is the SHA-256 domain separation tag for full systems.
	DomainTagCore = "scon/core/0.1"
	// DomainTagExpr is the SHA-256 domain separation tag for expression controls.
	DomainTagExpr = "scon/core-expr/0.1"
)

// Carrier identifies the static type carrier of an expression.
type Carrier struct {
	Kind string // "Bool", "Int", "Enum", "Record", "Unit"
	Name string // type name for Enum or Record
}

func (c Carrier) String() string {
	if c.Name != "" {
		return c.Kind + ":" + c.Name
	}
	return c.Kind
}

// Domain represents a bounded finite domain (or Unit for absent feature result).
type Domain struct {
	Kind string   // "boolean", "interval", "named", "unit"
	Lo   *big.Int // inclusive lower bound for "interval"
	Hi   *big.Int // inclusive upper bound for "interval"
	Name string   // enum or record name for "named"
}

func (d Domain) canonical() string {
	switch d.Kind {
	case "boolean":
		return "(boolean)"
	case "interval":
		return "(interval " + d.Lo.String() + " " + d.Hi.String() + ")"
	case "named":
		return "(named " + d.Name + ")"
	case "unit":
		return "(unit)"
	default:
		panic("invalid domain kind: " + d.Kind)
	}
}

// TypeDecl represents an enum or flat record declaration.
type TypeDecl struct {
	Kind   string // "enum" or "record"
	Name   string
	Cases  []string // sorted ASCII for enum
	Fields []Field  // sorted ASCII by Name for record
}

// Field pairs a name with a domain (or scalar carrier for rule formals).
type Field struct {
	Name      string
	Domain    Domain  // used for record fields, state, feature inputs
	Carrier   Carrier // resolved static carrier
	IsIntCar  bool    // true only for rule formals typed as unbounded Int
	CarrierIR string  // canonical IR for rule formals
}

// StateDecl is a validated state field with its closed initializer expression.
type StateDecl struct {
	Name    string
	Domain  Domain
	Carrier Carrier
	Init    Expr
}

// RuleDecl is a validated closed, acyclic local pure function.
type RuleDecl struct {
	Name      string
	Formals   []Field // positional order
	ReturnCar Carrier
	ReturnIR  string
	Body      Expr
}

// Claim is a named Boolean predicate inside a specific phase.
type Claim struct {
	Label string
	Expr  Expr
	Span  Span
}

// NextEq assigns a successor expression to one state field in a reference model.
type NextEq struct {
	Name string
	Expr Expr
}

// Feature is a validated public operation (reference model or behavioral relation).
type Feature struct {
	Name           string
	Relation       bool
	Inputs         []Field // sorted ASCII by Name
	ResultDomain   Domain
	ResultCarrier  Carrier  // Kind == "Unit" if omitted
	Assumptions    []Claim  // sorted ASCII by Label
	Requirements   []Claim  // sorted ASCII by Label
	Changes        []string // sorted ASCII
	Unchanged      []string // sorted ASCII
	NextFields     []NextEq // sorted ASCII by Name (models only)
	Output         Expr     // nil if relation or Unit result
	Postconditions []Claim  // sorted ASCII by Label
}

// System is the immutable, typed Core IR of a validated SCON 0.1 unit.
type System struct {
	Version    string
	Name       string
	SourceSHA  string
	Types      []TypeDecl  // sorted ASCII by Name
	States     []StateDecl // sorted ASCII by Name
	Rules      []RuleDecl  // sorted ASCII by Name
	Invariants []Claim     // sorted ASCII by Label
	Steps      []Claim     // sorted ASCII by Label
	Features   []Feature   // sorted ASCII by Name

	// Lookup indexes built at elaboration time.
	enums      map[string]map[string]bool
	records    map[string]TypeDecl
	stateMap   map[string]StateDecl
	ruleMap    map[string]RuleDecl
	featureMap map[string]Feature
}

// Expr is a validated, typed Core IR expression node.
type Expr interface {
	exprNode()
	Carrier() Carrier
	CanonicalBytes() string
}

type exprBase struct{ carrier Carrier }

func (e exprBase) Carrier() Carrier { return e.carrier }

// IntLit is an exact arbitrary-precision integer literal.
type IntLit struct {
	exprBase
	Value *big.Int
}

func (*IntLit) exprNode()                {}
func (e *IntLit) CanonicalBytes() string { return "(int " + e.Value.String() + ")" }

// BoolLit is a Boolean literal.
type BoolLit struct {
	exprBase
	Value bool
}

func (*BoolLit) exprNode() {}
func (e *BoolLit) CanonicalBytes() string {
	if e.Value {
		return "(bool true)"
	}
	return "(bool false)"
}

// EnumVal is a qualified enum case literal.
type EnumVal struct {
	exprBase
	TypeName string
	CaseName string
}

func (*EnumVal) exprNode() {}
func (e *EnumVal) CanonicalBytes() string {
	return "(enum_value " + e.TypeName + " " + e.CaseName + ")"
}

// RefExpr references a parameter, current invariant field, pre/post state field, or result.
type RefExpr struct {
	exprBase
	Kind string // "param", "current", "pre", "post", "result"
	Name string // empty for "result"
}

func (*RefExpr) exprNode() {}
func (e *RefExpr) CanonicalBytes() string {
	if e.Kind == "result" {
		return "(result)"
	}
	return "(" + e.Kind + " " + e.Name + ")"
}

// RecordEntry is one field assignment in a ConstructExpr.
type RecordEntry struct {
	Name string
	Expr Expr
}

// ConstructExpr constructs a flat record value with entries sorted by ASCII field name.
type ConstructExpr struct {
	exprBase
	TypeName string
	Entries  []RecordEntry // sorted ASCII by Name
}

func (*ConstructExpr) exprNode() {}
func (e *ConstructExpr) CanonicalBytes() string {
	var b strings.Builder
	b.WriteString("(construct ")
	b.WriteString(e.TypeName)
	b.WriteString(" (entries")
	for _, ent := range e.Entries {
		b.WriteString(" (entry ")
		b.WriteString(ent.Name)
		b.WriteByte(' ')
		b.WriteString(ent.Expr.CanonicalBytes())
		b.WriteByte(')')
	}
	b.WriteString("))")
	return b.String()
}

// ProjectExpr projects a field from a record expression.
type ProjectExpr struct {
	exprBase
	Target Expr
	Field  string
}

func (*ProjectExpr) exprNode() {}
func (e *ProjectExpr) CanonicalBytes() string {
	return "(project " + e.Target.CanonicalBytes() + " " + e.Field + ")"
}

// CallExpr invokes a local closed rule with positional arguments.
type CallExpr struct {
	exprBase
	RuleName string
	Args     []Expr
}

func (*CallExpr) exprNode() {}
func (e *CallExpr) CanonicalBytes() string {
	var b strings.Builder
	b.WriteString("(call ")
	b.WriteString(e.RuleName)
	b.WriteString(" (arguments")
	for _, a := range e.Args {
		b.WriteByte(' ')
		b.WriteString(a.CanonicalBytes())
	}
	b.WriteString("))")
	return b.String()
}

// UnaryExpr represents logical negation (not).
type UnaryExpr struct {
	exprBase
	Op  string // "not"
	Arg Expr
}

func (*UnaryExpr) exprNode()                {}
func (e *UnaryExpr) CanonicalBytes() string { return "(" + e.Op + " " + e.Arg.CanonicalBytes() + ")" }

// BinaryExpr represents add, sub, eq, lt, le, and, or.
type BinaryExpr struct {
	exprBase
	Op    string
	Left  Expr
	Right Expr
}

func (*BinaryExpr) exprNode() {}
func (e *BinaryExpr) CanonicalBytes() string {
	return "(" + e.Op + " " + e.Left.CanonicalBytes() + " " + e.Right.CanonicalBytes() + ")"
}

// MulConstExpr represents exact integer multiplication by a signed literal constant.
type MulConstExpr struct {
	exprBase
	Coeff *big.Int
	Arg   Expr
}

func (*MulConstExpr) exprNode() {}
func (e *MulConstExpr) CanonicalBytes() string {
	return "(mul_const " + e.Coeff.String() + " " + e.Arg.CanonicalBytes() + ")"
}

// DivFloorExpr represents exact mathematical floor division by a strictly positive literal.
type DivFloorExpr struct {
	exprBase
	Dividend Expr
	Divisor  *big.Int
}

func (*DivFloorExpr) exprNode() {}
func (e *DivFloorExpr) CanonicalBytes() string {
	return "(div_floor " + e.Dividend.CanonicalBytes() + " " + e.Divisor.String() + ")"
}

// IfExpr represents conditional choice with equal branch carriers.
type IfExpr struct {
	exprBase
	Cond Expr
	Yes  Expr
	No   Expr
}

func (*IfExpr) exprNode() {}
func (e *IfExpr) CanonicalBytes() string {
	return "(if " + e.Cond.CanonicalBytes() + " " + e.Yes.CanonicalBytes() + " " + e.No.CanonicalBytes() + ")"
}

// Load parses, binds, type-checks and lowers native SCON 0.1 source bytes
// directly into an immutable Core IR System without any JSON dependency.
func Load(raw []byte) (*System, error) {
	if len(raw) > MaxSourceBytes {
		return nil, diag(Span{}, "UNSUPPORTED", "", "source byte budget exceeded")
	}
	unit, err := parse(raw)
	if err != nil {
		return nil, err
	}
	sys, err := elaborate(unit)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	sys.SourceSHA = hex.EncodeToString(sum[:])
	return sys, nil
}

// DigestBytes computes lowercase SHA-256(ASCII(domainTag) || 0x00 || ASCII(nodeBytes)).
func DigestBytes(domainTag, nodeBytes string) string {
	h := sha256.New()
	h.Write([]byte(domainTag))
	h.Write([]byte{0})
	h.Write([]byte(nodeBytes))
	return hex.EncodeToString(h.Sum(nil))
}

// CanonicalBytes serializes the full System into the canonical Core IR S-expression.
func (s *System) CanonicalBytes() string {
	var b strings.Builder
	b.WriteString("(system ")
	b.WriteString(s.Version)
	b.WriteByte(' ')
	b.WriteString(s.Name)

	b.WriteString(" (types")
	for _, td := range s.Types {
		if td.Kind == "enum" {
			b.WriteString(" (enum ")
			b.WriteString(td.Name)
			b.WriteString(" (cases")
			for _, c := range td.Cases {
				b.WriteByte(' ')
				b.WriteString(c)
			}
			b.WriteString("))")
		} else {
			b.WriteString(" (record ")
			b.WriteString(td.Name)
			b.WriteString(" (fields")
			for _, f := range td.Fields {
				b.WriteString(" (field ")
				b.WriteString(f.Name)
				b.WriteByte(' ')
				b.WriteString(f.Domain.canonical())
				b.WriteByte(')')
			}
			b.WriteString("))")
		}
	}
	b.WriteByte(')')

	b.WriteString(" (state")
	for _, st := range s.States {
		b.WriteString(" (initial ")
		b.WriteString(st.Name)
		b.WriteByte(' ')
		b.WriteString(st.Domain.canonical())
		b.WriteByte(' ')
		b.WriteString(st.Init.CanonicalBytes())
		b.WriteByte(')')
	}
	b.WriteByte(')')

	b.WriteString(" (rules")
	for _, r := range s.Rules {
		b.WriteString(" (rule ")
		b.WriteString(r.Name)
		b.WriteString(" (formals")
		for _, f := range r.Formals {
			b.WriteString(" (field ")
			b.WriteString(f.Name)
			b.WriteByte(' ')
			b.WriteString(f.CarrierIR)
			b.WriteByte(')')
		}
		b.WriteString(") ")
		b.WriteString(r.ReturnIR)
		b.WriteByte(' ')
		b.WriteString(r.Body.CanonicalBytes())
		b.WriteByte(')')
	}
	b.WriteByte(')')

	writeClaims := func(tag string, claims []Claim) {
		b.WriteString(" (")
		b.WriteString(tag)
		for _, cl := range claims {
			b.WriteString(" (claim ")
			b.WriteString(cl.Label)
			b.WriteByte(' ')
			b.WriteString(cl.Expr.CanonicalBytes())
			b.WriteByte(')')
		}
		b.WriteByte(')')
	}
	writeClaims("invariants", s.Invariants)
	writeClaims("steps", s.Steps)

	b.WriteString(" (features")
	for _, f := range s.Features {
		b.WriteString(" (feature ")
		b.WriteString(f.Name)
		b.WriteString(" (inputs")
		for _, in := range f.Inputs {
			b.WriteString(" (field ")
			b.WriteString(in.Name)
			b.WriteByte(' ')
			b.WriteString(in.Domain.canonical())
			b.WriteByte(')')
		}
		b.WriteString(") ")
		b.WriteString(f.ResultDomain.canonical())
		writeClaims("assumptions", f.Assumptions)
		writeClaims("requirements", f.Requirements)

		b.WriteString(" (frame (changes")
		for _, ch := range f.Changes {
			b.WriteByte(' ')
			b.WriteString(ch)
		}
		b.WriteString(") (unchanged")
		for _, u := range f.Unchanged {
			b.WriteByte(' ')
			b.WriteString(u)
		}
		b.WriteString(")) ")

		if f.Relation {
			b.WriteString("(relation)")
		} else {
			b.WriteString("(model (next_fields")
			for _, ne := range f.NextFields {
				b.WriteString(" (next ")
				b.WriteString(ne.Name)
				b.WriteByte(' ')
				b.WriteString(ne.Expr.CanonicalBytes())
				b.WriteByte(')')
			}
			b.WriteString(") ")
			if f.Output == nil {
				b.WriteString("(unit)")
			} else {
				b.WriteString(f.Output.CanonicalBytes())
			}
			b.WriteByte(')')
		}

		writeClaims("postconditions", f.Postconditions)
		b.WriteByte(')')
	}
	b.WriteString("))")
	return b.String()
}

// ContractIRHash returns the domain-separated SHA-256 digest of the canonical Core IR.
func (s *System) ContractIRHash() string {
	return DigestBytes(DomainTagCore, s.CanonicalBytes())
}

// --- Binder, Type Checker and Core IR Elaboration ---

func parseBigInt(text string, span Span) (*big.Int, error) {
	v, ok := new(big.Int).SetString(text, 10)
	if !ok {
		return nil, diag(span, "LEX_ERROR", "", "invalid integer literal %q", text)
	}
	return v, nil
}

func elaborate(u *astUnit) (*System, error) {
	sysNames := make(map[string]bool)
	enumDecls := make(map[string]*astEnumDecl)
	recordDecls := make(map[string]*astRecordDecl)
	stateDecls := make(map[string]*astStateDecl)
	ruleDecls := make(map[string]*astRuleDecl)
	invDecls := make(map[string]*astInvariantDecl)
	stepDecls := make(map[string]*astInvariantDecl)
	featureDecls := make(map[string]*astFeatureDecl)
	sysClaimLabels := make(map[string]bool)

	regSys := func(name string, span Span) error {
		if sysNames[name] {
			return diag(span, "DUPLICATE_NAME", u.name, "duplicate system declaration %q", name)
		}
		sysNames[name] = true
		return nil
	}

	for _, d := range u.decls {
		switch td := d.(type) {
		case *astEnumDecl:
			if err := regSys(td.name, td.span); err != nil {
				return nil, err
			}
			seen := make(map[string]bool)
			for _, c := range td.cases {
				if seen[c] {
					return nil, diag(td.span, "DUPLICATE_NAME", td.name, "duplicate enum case %q", c)
				}
				seen[c] = true
			}
			enumDecls[td.name] = td
		case *astRecordDecl:
			if err := regSys(td.name, td.span); err != nil {
				return nil, err
			}
			seen := make(map[string]bool)
			for _, f := range td.fields {
				if seen[f.name] {
					return nil, diag(f.span, "DUPLICATE_NAME", td.name, "duplicate record field %q", f.name)
				}
				seen[f.name] = true
			}
			recordDecls[td.name] = td
		case *astStateDecl:
			if err := regSys(td.name, td.span); err != nil {
				return nil, err
			}
			stateDecls[td.name] = td
		case *astRuleDecl:
			if err := regSys(td.name, td.span); err != nil {
				return nil, err
			}
			ruleDecls[td.name] = td
		case *astInvariantDecl:
			if sysClaimLabels[td.label] {
				return nil, diag(td.span, "DUPLICATE_LABEL", u.name, "duplicate system invariant/step label %q", td.label)
			}
			sysClaimLabels[td.label] = true
			if td.kind == "invariant" {
				invDecls[td.label] = td
			} else {
				stepDecls[td.label] = td
			}
		case *astFeatureDecl:
			if err := regSys(td.name, td.span); err != nil {
				return nil, err
			}
			featureDecls[td.name] = td
		}
	}

	if len(featureDecls) == 0 {
		return nil, diag(u.span, "MISSING_FEATURE", u.name, "system must declare at least one feature")
	}

	sys := &System{
		Version:    u.version,
		Name:       u.name,
		enums:      make(map[string]map[string]bool),
		records:    make(map[string]TypeDecl),
		stateMap:   make(map[string]StateDecl),
		ruleMap:    make(map[string]RuleDecl),
		featureMap: make(map[string]Feature),
	}

	for ename, ed := range enumDecls {
		cases := slices.Clone(ed.cases)
		slices.Sort(cases)
		cset := make(map[string]bool, len(cases))
		for _, c := range cases {
			cset[c] = true
		}
		sys.enums[ename] = cset
		sys.Types = append(sys.Types, TypeDecl{Kind: "enum", Name: ename, Cases: cases})
	}

	checkDomain := func(ad astDomain, scalarOnly bool, owner string) (Domain, Carrier, error) {
		switch ad.kind {
		case "boolean":
			return Domain{Kind: "boolean"}, Carrier{Kind: "Bool"}, nil
		case "interval":
			lo, err := parseBigInt(ad.lo, ad.span)
			if err != nil {
				return Domain{}, Carrier{}, err
			}
			hi, err := parseBigInt(ad.hi, ad.span)
			if err != nil {
				return Domain{}, Carrier{}, err
			}
			if lo.Cmp(hi) > 0 {
				return Domain{}, Carrier{}, diag(ad.span, "INVALID_DOMAIN", owner, "inverted interval [%s..%s]", ad.lo, ad.hi)
			}
			return Domain{Kind: "interval", Lo: lo, Hi: hi}, Carrier{Kind: "Int"}, nil
		case "named":
			if _, ok := enumDecls[ad.name]; ok {
				return Domain{Kind: "named", Name: ad.name}, Carrier{Kind: "Enum", Name: ad.name}, nil
			}
			if _, ok := recordDecls[ad.name]; ok {
				if scalarOnly {
					return Domain{}, Carrier{}, diag(ad.span, "TYPE_ERROR", owner, "nested record type %q is forbidden", ad.name)
				}
				return Domain{Kind: "named", Name: ad.name}, Carrier{Kind: "Record", Name: ad.name}, nil
			}
			return Domain{}, Carrier{}, diag(ad.span, "UNKNOWN_TYPE", owner, "unknown domain type %q", ad.name)
		case "unit":
			return Domain{Kind: "unit"}, Carrier{Kind: "Unit"}, nil
		default:
			return Domain{}, Carrier{}, diag(ad.span, "TYPE_ERROR", owner, "invalid domain %q", ad.kind)
		}
	}

	checkCarrier := func(ac astCarrier, owner string) (Carrier, string, error) {
		switch ac.kind {
		case "boolean":
			return Carrier{Kind: "Bool"}, "(boolean)", nil
		case "integer":
			return Carrier{Kind: "Int"}, "(integer)", nil
		case "named":
			if _, ok := enumDecls[ac.name]; ok {
				return Carrier{Kind: "Enum", Name: ac.name}, "(named " + ac.name + ")", nil
			}
			return Carrier{}, "", diag(ac.span, "TYPE_ERROR", owner, "rule carrier %q must be scalar (Bool, Int or enum)", ac.name)
		default:
			return Carrier{}, "", diag(ac.span, "TYPE_ERROR", owner, "invalid carrier %q", ac.kind)
		}
	}

	// Elaborate records (flat scalar fields only).
	for rname, rd := range recordDecls {
		fields := make([]Field, 0, len(rd.fields))
		for _, f := range rd.fields {
			dom, car, err := checkDomain(f.domain, true, rname)
			if err != nil {
				return nil, err
			}
			fields = append(fields, Field{Name: f.name, Domain: dom, Carrier: car})
		}
		slices.SortFunc(fields, func(a, b Field) int { return strings.Compare(a.Name, b.Name) })
		td := TypeDecl{Kind: "record", Name: rname, Fields: fields}
		sys.records[rname] = td
		sys.Types = append(sys.Types, td)
	}
	slices.SortFunc(sys.Types, func(a, b TypeDecl) int { return strings.Compare(a.Name, b.Name) })

	// Elaborate state domains (initializers checked after rule signatures).
	stateOrder := make([]string, 0, len(stateDecls))
	for sname, sd := range stateDecls {
		dom, car, err := checkDomain(sd.domain, false, sname)
		if err != nil {
			return nil, err
		}
		sys.stateMap[sname] = StateDecl{Name: sname, Domain: dom, Carrier: car}
		stateOrder = append(stateOrder, sname)
	}
	slices.Sort(stateOrder)

	// Elaborate rule signatures and check acyclicity.
	ruleOrder := make([]string, 0, len(ruleDecls))
	for rname, rd := range ruleDecls {
		seenParams := make(map[string]bool)
		formals := make([]Field, 0, len(rd.formals))
		for _, fm := range rd.formals {
			if sysNames[fm.name] {
				return nil, diag(fm.span, "SHADOWING", rname, "rule parameter %q shadows system declaration", fm.name)
			}
			if seenParams[fm.name] {
				return nil, diag(fm.span, "DUPLICATE_NAME", rname, "duplicate rule parameter %q", fm.name)
			}
			seenParams[fm.name] = true
			car, carIR, err := checkCarrier(fm.carrier, rname)
			if err != nil {
				return nil, err
			}
			formals = append(formals, Field{
				Name:      fm.name,
				Carrier:   car,
				IsIntCar:  fm.carrier.kind == "integer",
				CarrierIR: carIR,
			})
		}
		retCar, retIR, err := checkCarrier(rd.carrier, rname)
		if err != nil {
			return nil, err
		}
		sys.ruleMap[rname] = RuleDecl{
			Name:      rname,
			Formals:   formals,
			ReturnCar: retCar,
			ReturnIR:  retIR,
		}
		ruleOrder = append(ruleOrder, rname)
	}
	slices.Sort(ruleOrder)

	// Detect rule call cycles (even under false guards).
	visiting := make(map[string]bool)
	visited := make(map[string]bool)
	var visitRule func(name string, span Span) error
	visitRule = func(name string, span Span) error {
		if visiting[name] {
			return diag(span, "RULE_CYCLE", name, "cyclic rule dependency involving %q", name)
		}
		if visited[name] {
			return nil
		}
		visiting[name] = true
		deps := make(map[string]Span)
		collectRuleCalls(ruleDecls[name].body, deps)
		for dep, dspan := range deps {
			if _, ok := ruleDecls[dep]; ok {
				if err := visitRule(dep, dspan); err != nil {
					return err
				}
			}
		}
		delete(visiting, name)
		visited[name] = true
		return nil
	}
	for _, rname := range ruleOrder {
		if err := visitRule(rname, ruleDecls[rname].span); err != nil {
			return nil, err
		}
	}

	if err := checkExpansion(u, ruleDecls); err != nil {
		return nil, err
	}
	type scope struct {
		owner        string
		params       map[string]Carrier
		allowCurrent bool
		allowPre     bool
		allowPost    bool
		resultCar    *Carrier
	}

	var unwrapIntLit func(astExpr) (*astIntExpr, bool)
	unwrapIntLit = func(e astExpr) (*astIntExpr, bool) {
		for {
			if p, ok := e.(*astParenExpr); ok {
				e = p.inner
				continue
			}
			lit, ok := e.(*astIntExpr)
			return lit, ok
		}
	}

	var checkExpr func(e astExpr, sc scope) (Expr, bool, error)
	checkExpr = func(e astExpr, sc scope) (Expr, bool, error) {
		switch node := e.(type) {
		case *astParenExpr:
			return checkExpr(node.inner, sc)
		case *astIntExpr:
			v, err := parseBigInt(node.value, node.span)
			if err != nil {
				return nil, false, err
			}
			return &IntLit{exprBase: exprBase{Carrier{Kind: "Int"}}, Value: v}, false, nil
		case *astBoolExpr:
			return &BoolLit{exprBase: exprBase{Carrier{Kind: "Bool"}}, Value: node.value}, false, nil
		case *astResultExpr:
			if sc.resultCar == nil {
				return nil, false, diag(node.span, "SCOPE_ERROR", sc.owner, "'result' is not in scope here")
			}
			return &RefExpr{exprBase: exprBase{*sc.resultCar}, Kind: "result"}, false, nil
		case *astStateRefExpr:
			if node.phase == "pre" && !sc.allowPre {
				return nil, false, diag(node.span, "SCOPE_ERROR", sc.owner, "'pre.%s' is not in scope here", node.name)
			}
			if node.phase == "post" && !sc.allowPost {
				return nil, false, diag(node.span, "SCOPE_ERROR", sc.owner, "'post.%s' is not in scope here", node.name)
			}
			st, ok := sys.stateMap[node.name]
			if !ok {
				return nil, false, diag(node.span, "UNKNOWN_NAME", sc.owner, "unknown state field %q", node.name)
			}
			return &RefExpr{exprBase: exprBase{st.Carrier}, Kind: node.phase, Name: node.name}, false, nil
		case *astIdentExpr:
			if car, ok := sc.params[node.name]; ok {
				return &RefExpr{exprBase: exprBase{car}, Kind: "param", Name: node.name}, false, nil
			}
			if sc.allowCurrent {
				if st, ok := sys.stateMap[node.name]; ok {
					return &RefExpr{exprBase: exprBase{st.Carrier}, Kind: "current", Name: node.name}, false, nil
				}
			}
			return nil, false, diag(node.span, "UNKNOWN_NAME", sc.owner, "unbound identifier %q", node.name)
		case *astDotExpr:
			if id, ok := node.target.(*astIdentExpr); ok {
				if cases, isEnum := sys.enums[id.name]; isEnum {
					if !cases[node.field] {
						return nil, false, diag(node.span, "UNKNOWN_CASE", sc.owner, "unknown case %q on enum %q", node.field, id.name)
					}
					return &EnumVal{
						exprBase: exprBase{Carrier{Kind: "Enum", Name: id.name}},
						TypeName: id.name,
						CaseName: node.field,
					}, false, nil
				}
			}
			target, _, err := checkExpr(node.target, sc)
			if err != nil {
				return nil, false, err
			}
			if target.Carrier().Kind != "Record" {
				return nil, false, diag(node.span, "TYPE_ERROR", sc.owner, "cannot project '.%s' from %s", node.field, target.Carrier())
			}
			rec := sys.records[target.Carrier().Name]
			for _, f := range rec.Fields {
				if f.Name == node.field {
					return &ProjectExpr{exprBase: exprBase{f.Carrier}, Target: target, Field: node.field}, false, nil
				}
			}
			return nil, false, diag(node.span, "UNKNOWN_FIELD", sc.owner, "unknown field %q on record %q", node.field, rec.Name)
		case *astConstructExpr:
			rec, ok := sys.records[node.typeName]
			if !ok {
				return nil, false, diag(node.span, "UNKNOWN_TYPE", sc.owner, "unknown record type %q", node.typeName)
			}
			expected := make(map[string]Carrier, len(rec.Fields))
			for _, f := range rec.Fields {
				expected[f.Name] = f.Carrier
			}
			supplied := make(map[string]Expr, len(node.entries))
			for _, ent := range node.entries {
				if _, dup := supplied[ent.name]; dup {
					return nil, false, diag(ent.span, "DUPLICATE_FIELD", sc.owner, "duplicate field %q in %s literal", ent.name, node.typeName)
				}
				wantCar, exists := expected[ent.name]
				if !exists {
					return nil, false, diag(ent.span, "UNKNOWN_FIELD", sc.owner, "unknown field %q in %s literal", ent.name, node.typeName)
				}
				valExpr, _, err := checkExpr(ent.expr, sc)
				if err != nil {
					return nil, false, err
				}
				if valExpr.Carrier() != wantCar {
					return nil, false, diag(ent.span, "TYPE_ERROR", sc.owner, "field %q of %s expects %s, got %s", ent.name, node.typeName, wantCar, valExpr.Carrier())
				}
				supplied[ent.name] = valExpr
			}
			if len(supplied) != len(expected) {
				return nil, false, diag(node.span, "MISSING_FIELD", sc.owner, "incomplete record literal for %s", node.typeName)
			}
			entries := make([]RecordEntry, 0, len(rec.Fields))
			for _, f := range rec.Fields {
				entries = append(entries, RecordEntry{Name: f.Name, Expr: supplied[f.Name]})
			}
			return &ConstructExpr{
				exprBase: exprBase{Carrier{Kind: "Record", Name: rec.Name}},
				TypeName: rec.Name,
				Entries:  entries,
			}, false, nil
		case *astCallExpr:
			rule, ok := sys.ruleMap[node.name]
			if !ok {
				return nil, false, diag(node.span, "UNKNOWN_RULE", sc.owner, "unknown rule %q", node.name)
			}
			if len(node.args) != len(rule.Formals) {
				return nil, false, diag(node.span, "ARITY_ERROR", sc.owner, "rule %q expects %d arguments, got %d", node.name, len(rule.Formals), len(node.args))
			}
			args := make([]Expr, 0, len(node.args))
			for i, a := range node.args {
				ae, _, err := checkExpr(a, sc)
				if err != nil {
					return nil, false, err
				}
				if ae.Carrier() != rule.Formals[i].Carrier {
					return nil, false, diag(a.exprSpan(), "TYPE_ERROR", sc.owner, "argument %d of rule %q expects %s, got %s", i+1, node.name, rule.Formals[i].Carrier, ae.Carrier())
				}
				args = append(args, ae)
			}
			return &CallExpr{exprBase: exprBase{rule.ReturnCar}, RuleName: node.name, Args: args}, false, nil
		case *astDivFloorExpr:
			d, err := parseBigInt(node.divisor, node.span)
			if err != nil {
				return nil, false, err
			}
			if d.Sign() <= 0 {
				return nil, false, diag(node.span, "INVALID_DIVISOR", sc.owner, "div_floor divisor must be strictly positive, got %s", node.divisor)
			}
			ae, _, err := checkExpr(node.dividend, sc)
			if err != nil {
				return nil, false, err
			}
			if ae.Carrier().Kind != "Int" {
				return nil, false, diag(node.dividend.exprSpan(), "TYPE_ERROR", sc.owner, "div_floor dividend must be Int, got %s", ae.Carrier())
			}
			return &DivFloorExpr{exprBase: exprBase{Carrier{Kind: "Int"}}, Dividend: ae, Divisor: d}, false, nil
		case *astUnaryExpr:
			ae, _, err := checkExpr(node.arg, sc)
			if err != nil {
				return nil, false, err
			}
			if ae.Carrier().Kind != "Bool" {
				return nil, false, diag(node.span, "TYPE_ERROR", sc.owner, "'not' requires Bool, got %s", ae.Carrier())
			}
			return &UnaryExpr{exprBase: exprBase{Carrier{Kind: "Bool"}}, Op: "not", Arg: ae}, false, nil
		case *astIfExpr:
			ce, _, err := checkExpr(node.cond, sc)
			if err != nil {
				return nil, false, err
			}
			if ce.Carrier().Kind != "Bool" {
				return nil, false, diag(node.cond.exprSpan(), "TYPE_ERROR", sc.owner, "'if' condition must be Bool, got %s", ce.Carrier())
			}
			ye, _, err := checkExpr(node.yes, sc)
			if err != nil {
				return nil, false, err
			}
			ne, _, err := checkExpr(node.no, sc)
			if err != nil {
				return nil, false, err
			}
			if ye.Carrier() != ne.Carrier() {
				return nil, false, diag(node.span, "TYPE_ERROR", sc.owner, "'if' branches must match carriers, got %s and %s", ye.Carrier(), ne.Carrier())
			}
			return &IfExpr{exprBase: exprBase{ye.Carrier()}, Cond: ce, Yes: ye, No: ne}, false, nil
		case *astBinaryExpr:
			if node.op == "mul" {
				leftLit, hasLeftLit := unwrapIntLit(node.left)
				rightLit, hasRightLit := unwrapIntLit(node.right)
				le, lMul, err := checkExpr(node.left, sc)
				if err != nil {
					return nil, false, err
				}
				re, rMul, err := checkExpr(node.right, sc)
				if err != nil {
					return nil, false, err
				}
				if le.Carrier().Kind != "Int" || re.Carrier().Kind != "Int" {
					return nil, false, diag(node.span, "TYPE_ERROR", sc.owner, "'*' requires Int operands")
				}
				if lMul || rMul {
					return nil, false, diag(node.span, "INVALID_PRODUCT", sc.owner, "directly nested literal multiplication is forbidden")
				}
				if !hasLeftLit && !hasRightLit {
					return nil, false, diag(node.span, "INVALID_PRODUCT", sc.owner, "multiplication requires at least one integer literal operand")
				}
				if hasLeftLit {
					k, err := parseBigInt(leftLit.value, leftLit.span)
					if err != nil {
						return nil, false, err
					}
					return &MulConstExpr{exprBase: exprBase{Carrier{Kind: "Int"}}, Coeff: k, Arg: re}, true, nil
				}
				k, err := parseBigInt(rightLit.value, rightLit.span)
				if err != nil {
					return nil, false, err
				}
				return &MulConstExpr{exprBase: exprBase{Carrier{Kind: "Int"}}, Coeff: k, Arg: le}, true, nil
			}
			le, _, err := checkExpr(node.left, sc)
			if err != nil {
				return nil, false, err
			}
			re, _, err := checkExpr(node.right, sc)
			if err != nil {
				return nil, false, err
			}
			boolCar := Carrier{Kind: "Bool"}
			intCar := Carrier{Kind: "Int"}
			switch node.op {
			case "add", "sub":
				if le.Carrier() != intCar || re.Carrier() != intCar {
					return nil, false, diag(node.span, "TYPE_ERROR", sc.owner, "%s requires Int operands", node.op)
				}
				return &BinaryExpr{exprBase: exprBase{intCar}, Op: node.op, Left: le, Right: re}, false, nil
			case "and", "or":
				if le.Carrier() != boolCar || re.Carrier() != boolCar {
					return nil, false, diag(node.span, "TYPE_ERROR", sc.owner, "%s requires Bool operands", node.op)
				}
				return &BinaryExpr{exprBase: exprBase{boolCar}, Op: node.op, Left: le, Right: re}, false, nil
			case "implies":
				if le.Carrier() != boolCar || re.Carrier() != boolCar {
					return nil, false, diag(node.span, "TYPE_ERROR", sc.owner, "'=>' requires Bool operands")
				}
				return &IfExpr{
					exprBase: exprBase{boolCar},
					Cond:     le,
					Yes:      re,
					No:       &BoolLit{exprBase: exprBase{boolCar}, Value: true},
				}, false, nil
			case "iff":
				if le.Carrier() != boolCar || re.Carrier() != boolCar {
					return nil, false, diag(node.span, "TYPE_ERROR", sc.owner, "'<=>' requires Bool operands")
				}
				return &BinaryExpr{exprBase: exprBase{boolCar}, Op: "eq", Left: le, Right: re}, false, nil
			case "==", "!=":
				if le.Carrier() != re.Carrier() {
					return nil, false, diag(node.span, "TYPE_ERROR", sc.owner, "%q requires matching carriers, got %s and %s", node.op, le.Carrier(), re.Carrier())
				}
				eq := &BinaryExpr{exprBase: exprBase{boolCar}, Op: "eq", Left: le, Right: re}
				if node.op == "==" {
					return eq, false, nil
				}
				return &UnaryExpr{exprBase: exprBase{boolCar}, Op: "not", Arg: eq}, false, nil
			case "<", "<=", ">", ">=":
				if le.Carrier() != intCar || re.Carrier() != intCar {
					return nil, false, diag(node.span, "TYPE_ERROR", sc.owner, "%q requires Int operands", node.op)
				}
				switch node.op {
				case "<":
					return &BinaryExpr{exprBase: exprBase{boolCar}, Op: "lt", Left: le, Right: re}, false, nil
				case "<=":
					return &BinaryExpr{exprBase: exprBase{boolCar}, Op: "le", Left: le, Right: re}, false, nil
				case ">":
					return &UnaryExpr{
						exprBase: exprBase{boolCar},
						Op:       "not",
						Arg:      &BinaryExpr{exprBase: exprBase{boolCar}, Op: "le", Left: le, Right: re},
					}, false, nil
				case ">=":
					return &UnaryExpr{
						exprBase: exprBase{boolCar},
						Op:       "not",
						Arg:      &BinaryExpr{exprBase: exprBase{boolCar}, Op: "lt", Left: le, Right: re},
					}, false, nil
				}
			}
		}
		return nil, false, diag(e.exprSpan(), "INTERNAL_ERROR", sc.owner, "unsupported AST node")
	}

	// Elaborate rule bodies.
	for _, rname := range ruleOrder {
		rd := ruleDecls[rname]
		r := sys.ruleMap[rname]
		pmap := make(map[string]Carrier, len(r.Formals))
		for _, fm := range r.Formals {
			pmap[fm.Name] = fm.Carrier
		}
		bodyExpr, _, err := checkExpr(rd.body, scope{owner: rname, params: pmap})
		if err != nil {
			return nil, err
		}
		if bodyExpr.Carrier() != r.ReturnCar {
			return nil, diag(rd.body.exprSpan(), "TYPE_ERROR", rname, "rule body expects %s, got %s", r.ReturnCar, bodyExpr.Carrier())
		}
		r.Body = bodyExpr
		sys.ruleMap[rname] = r
		sys.Rules = append(sys.Rules, r)
	}

	// Elaborate state initializers.
	for _, sname := range stateOrder {
		sd := stateDecls[sname]
		st := sys.stateMap[sname]
		initExpr, _, err := checkExpr(sd.init, scope{owner: sname})
		if err != nil {
			return nil, err
		}
		if initExpr.Carrier() != st.Carrier {
			return nil, diag(sd.init.exprSpan(), "TYPE_ERROR", sname, "state initializer expects %s, got %s", st.Carrier, initExpr.Carrier())
		}
		st.Init = initExpr
		sys.stateMap[sname] = st
		sys.States = append(sys.States, st)
	}

	// Elaborate system invariants and step invariants.
	invLabels := make([]string, 0, len(invDecls))
	for l := range invDecls {
		invLabels = append(invLabels, l)
	}
	slices.Sort(invLabels)
	for _, l := range invLabels {
		d := invDecls[l]
		expr, _, err := checkExpr(d.expr, scope{owner: "invariant." + l, allowCurrent: true})
		if err != nil {
			return nil, err
		}
		if expr.Carrier().Kind != "Bool" {
			return nil, diag(d.span, "TYPE_ERROR", l, "invariant must have Bool carrier")
		}
		sys.Invariants = append(sys.Invariants, Claim{Label: l, Expr: expr, Span: d.span})
	}

	stepLabels := make([]string, 0, len(stepDecls))
	for l := range stepDecls {
		stepLabels = append(stepLabels, l)
	}
	slices.Sort(stepLabels)
	for _, l := range stepLabels {
		d := stepDecls[l]
		expr, _, err := checkExpr(d.expr, scope{owner: "step." + l, allowPre: true, allowPost: true})
		if err != nil {
			return nil, err
		}
		if expr.Carrier().Kind != "Bool" {
			return nil, diag(d.span, "TYPE_ERROR", l, "step invariant must have Bool carrier")
		}
		sys.Steps = append(sys.Steps, Claim{Label: l, Expr: expr, Span: d.span})
	}

	// Elaborate features.
	featOrder := make([]string, 0, len(featureDecls))
	for fn := range featureDecls {
		featOrder = append(featOrder, fn)
	}
	slices.Sort(featOrder)

	for _, fname := range featOrder {
		fd := featureDecls[fname]
		inParams := make(map[string]Carrier, len(fd.inputs))
		inputs := make([]Field, 0, len(fd.inputs))
		for _, in := range fd.inputs {
			if sysNames[in.name] {
				return nil, diag(in.span, "SHADOWING", fname, "feature parameter %q shadows system declaration", in.name)
			}
			if _, dup := inParams[in.name]; dup {
				return nil, diag(in.span, "DUPLICATE_NAME", fname, "duplicate feature parameter %q", in.name)
			}
			dom, car, err := checkDomain(in.domain, false, fname)
			if err != nil {
				return nil, err
			}
			inParams[in.name] = car
			inputs = append(inputs, Field{Name: in.name, Domain: dom, Carrier: car})
		}
		slices.SortFunc(inputs, func(a, b Field) int { return strings.Compare(a.Name, b.Name) })

		resDom, resCar, err := checkDomain(fd.resultType, false, fname)
		if err != nil {
			return nil, err
		}
		if resCar.Kind == "Unit" && len(sys.States) == 0 {
			return nil, diag(fd.span, "MISSING_RESULT", fname, "stateless feature must declare a result type")
		}
		var resCarPtr *Carrier
		if resCar.Kind != "Unit" {
			c := resCar
			resCarPtr = &c
		}

		clauseLabels := make(map[string]bool)
		var assumes, requires, ensures []Claim
		nextEqs := make(map[string]Expr)
		changesSet := make(map[string]bool)
		unchangedSet := make(map[string]bool)
		var outputExpr Expr

		for _, it := range fd.items {
			switch it.kind {
			case "assume", "requires", "ensures":
				if clauseLabels[it.label] {
					return nil, diag(it.span, "DUPLICATE_LABEL", fname, "duplicate clause label %q", it.label)
				}
				clauseLabels[it.label] = true
				sc := scope{owner: fname, params: inParams, allowPre: true}
				if it.kind == "ensures" {
					sc.allowPost = true
					sc.resultCar = resCarPtr
				}
				expr, _, err := checkExpr(it.expr, sc)
				if err != nil {
					return nil, err
				}
				if expr.Carrier().Kind != "Bool" {
					return nil, diag(it.span, "TYPE_ERROR", fname, "%s %q must have Bool carrier", it.kind, it.label)
				}
				cl := Claim{Label: it.label, Expr: expr, Span: it.span}
				switch it.kind {
				case "assume":
					assumes = append(assumes, cl)
				case "requires":
					requires = append(requires, cl)
				case "ensures":
					ensures = append(ensures, cl)
				}
			case "next":
				if fd.relation {
					return nil, diag(it.span, "MODE_ERROR", fname, "relation feature cannot contain 'next' equation")
				}
				st, ok := sys.stateMap[it.name]
				if !ok {
					return nil, diag(it.span, "UNKNOWN_NAME", fname, "unknown state field %q in 'next'", it.name)
				}
				if changesSet[it.name] || unchangedSet[it.name] {
					return nil, diag(it.span, "DUPLICATE_FRAME", fname, "duplicate frame coverage for field %q", it.name)
				}
				expr, _, err := checkExpr(it.expr, scope{owner: fname, params: inParams, allowPre: true})
				if err != nil {
					return nil, err
				}
				if expr.Carrier() != st.Carrier {
					return nil, diag(it.span, "TYPE_ERROR", fname, "next %q expects %s, got %s", it.name, st.Carrier, expr.Carrier())
				}
				nextEqs[it.name] = expr
				changesSet[it.name] = true
			case "result":
				if fd.relation {
					return nil, diag(it.span, "MODE_ERROR", fname, "relation feature cannot contain 'result' equation")
				}
				if resCarPtr == nil {
					return nil, diag(it.span, "MODE_ERROR", fname, "feature has no result type")
				}
				if outputExpr != nil {
					return nil, diag(it.span, "DUPLICATE_RESULT", fname, "duplicate 'result' equation")
				}
				expr, _, err := checkExpr(it.expr, scope{owner: fname, params: inParams, allowPre: true})
				if err != nil {
					return nil, err
				}
				if expr.Carrier() != *resCarPtr {
					return nil, diag(it.span, "TYPE_ERROR", fname, "result expects %s, got %s", *resCarPtr, expr.Carrier())
				}
				outputExpr = expr
			case "changes":
				if !fd.relation {
					return nil, diag(it.span, "MODE_ERROR", fname, "reference feature cannot contain 'changes'")
				}
				for _, sf := range it.names {
					if _, ok := sys.stateMap[sf]; !ok {
						return nil, diag(it.span, "UNKNOWN_NAME", fname, "unknown state field %q in 'changes'", sf)
					}
					if changesSet[sf] || unchangedSet[sf] {
						return nil, diag(it.span, "DUPLICATE_FRAME", fname, "duplicate frame coverage for field %q", sf)
					}
					changesSet[sf] = true
				}
			case "unchanged":
				for _, sf := range it.names {
					if _, ok := sys.stateMap[sf]; !ok {
						return nil, diag(it.span, "UNKNOWN_NAME", fname, "unknown state field %q in 'unchanged'", sf)
					}
					if changesSet[sf] || unchangedSet[sf] {
						return nil, diag(it.span, "DUPLICATE_FRAME", fname, "duplicate frame coverage for field %q", sf)
					}
					unchangedSet[sf] = true
				}
			}
		}

		// Verify complete frame coverage.
		if len(changesSet)+len(unchangedSet) != len(sys.stateMap) {
			return nil, diag(fd.span, "INCOMPLETE_FRAME", fname, "incomplete frame coverage")
		}
		if fd.relation {
			if len(ensures) == 0 {
				return nil, diag(fd.span, "MISSING_ENSURES", fname, "relation feature requires at least one 'ensures' clause")
			}
		} else {
			if resCarPtr != nil && outputExpr == nil {
				return nil, diag(fd.span, "MISSING_RESULT", fname, "model feature missing required 'result' equation")
			}
		}

		sortClaims := func(cs []Claim) {
			slices.SortFunc(cs, func(a, b Claim) int { return strings.Compare(a.Label, b.Label) })
		}
		sortClaims(assumes)
		sortClaims(requires)
		sortClaims(ensures)

		changes := make([]string, 0, len(changesSet))
		for k := range changesSet {
			changes = append(changes, k)
		}
		slices.Sort(changes)

		unchanged := make([]string, 0, len(unchangedSet))
		for k := range unchangedSet {
			unchanged = append(unchanged, k)
		}
		slices.Sort(unchanged)

		nextList := make([]NextEq, 0, len(nextEqs))
		for _, k := range changes {
			if expr, ok := nextEqs[k]; ok {
				nextList = append(nextList, NextEq{Name: k, Expr: expr})
			}
		}

		feat := Feature{
			Name:           fname,
			Relation:       fd.relation,
			Inputs:         inputs,
			ResultDomain:   resDom,
			ResultCarrier:  resCar,
			Assumptions:    assumes,
			Requirements:   requires,
			Changes:        changes,
			Unchanged:      unchanged,
			NextFields:     nextList,
			Output:         outputExpr,
			Postconditions: ensures,
		}
		sys.featureMap[fname] = feat
		sys.Features = append(sys.Features, feat)
	}

	return sys, nil
}

func collectRuleCalls(e astExpr, out map[string]Span) {
	switch node := e.(type) {
	case *astCallExpr:
		out[node.name] = node.span
		for _, a := range node.args {
			collectRuleCalls(a, out)
		}
	case *astIfExpr:
		collectRuleCalls(node.cond, out)
		collectRuleCalls(node.yes, out)
		collectRuleCalls(node.no, out)
	case *astBinaryExpr:
		collectRuleCalls(node.left, out)
		collectRuleCalls(node.right, out)
	case *astUnaryExpr:
		collectRuleCalls(node.arg, out)
	case *astDotExpr:
		collectRuleCalls(node.target, out)
	case *astDivFloorExpr:
		collectRuleCalls(node.dividend, out)
	case *astParenExpr:
		collectRuleCalls(node.inner, out)
	case *astConstructExpr:
		for _, ent := range node.entries {
			collectRuleCalls(ent.expr, out)
		}
	}
}
