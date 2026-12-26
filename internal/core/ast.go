package core

type astUnit struct {
	version string
	name    string
	span    Span
	decls   []astDecl
}

type astDecl interface{ astDeclNode() }

type astEnumDecl struct {
	name  string
	cases []string
	span  Span
}

func (*astEnumDecl) astDeclNode() {}

type astField struct {
	name   string
	domain astDomain
	span   Span
}

type astRecordDecl struct {
	name   string
	fields []astField
	span   Span
}

func (*astRecordDecl) astDeclNode() {}

type astDomain struct {
	kind string // "boolean", "interval", "named", "unit"
	lo   string
	hi   string
	name string
	span Span
}

type astCarrier struct {
	kind string // "boolean", "integer", "named"
	name string
	span Span
}

type astStateDecl struct {
	name   string
	domain astDomain
	init   astExpr
	span   Span
}

func (*astStateDecl) astDeclNode() {}

type astFormal struct {
	name    string
	carrier astCarrier
	span    Span
}

type astRuleDecl struct {
	name    string
	formals []astFormal
	carrier astCarrier
	body    astExpr
	span    Span
}

func (*astRuleDecl) astDeclNode() {}

type astInvariantDecl struct {
	kind  string // "invariant" or "step"
	label string
	expr  astExpr
	span  Span
}

func (*astInvariantDecl) astDeclNode() {}

type astFeatureDecl struct {
	relation   bool
	name       string
	inputs     []astField
	resultType astDomain // kind == "unit" if omitted
	items      []astItem
	span       Span
}

func (*astFeatureDecl) astDeclNode() {}

type astItem struct {
	kind  string // "assume", "requires", "ensures", "next", "result", "changes", "unchanged"
	label string
	name  string
	names []string
	expr  astExpr
	span  Span
}

type astExpr interface {
	astExprNode()
	exprSpan() Span
}

type astIntExpr struct {
	value string
	span  Span
}

func (*astIntExpr) astExprNode()     {}
func (e *astIntExpr) exprSpan() Span { return e.span }

type astBoolExpr struct {
	value bool
	span  Span
}

func (*astBoolExpr) astExprNode()     {}
func (e *astBoolExpr) exprSpan() Span { return e.span }

type astResultExpr struct {
	span Span
}

func (*astResultExpr) astExprNode()     {}
func (e *astResultExpr) exprSpan() Span { return e.span }

type astStateRefExpr struct {
	phase string // "pre" or "post"
	name  string
	span  Span
}

func (*astStateRefExpr) astExprNode()     {}
func (e *astStateRefExpr) exprSpan() Span { return e.span }

type astIdentExpr struct {
	name string
	span Span
}

func (*astIdentExpr) astExprNode()     {}
func (e *astIdentExpr) exprSpan() Span { return e.span }

type astParenExpr struct {
	inner astExpr
	span  Span
}

func (*astParenExpr) astExprNode()     {}
func (e *astParenExpr) exprSpan() Span { return e.span }

type astUnaryExpr struct {
	op   string // "not"
	arg  astExpr
	span Span
}

func (*astUnaryExpr) astExprNode()     {}
func (e *astUnaryExpr) exprSpan() Span { return e.span }

type astBinaryExpr struct {
	op    string // "add", "sub", "mul", "and", "or", "implies", "iff", "==", "!=", "<", "<=", ">", ">="
	left  astExpr
	right astExpr
	span  Span
}

func (*astBinaryExpr) astExprNode()     {}
func (e *astBinaryExpr) exprSpan() Span { return e.span }

type astIfExpr struct {
	cond astExpr
	yes  astExpr
	no   astExpr
	span Span
}

func (*astIfExpr) astExprNode()     {}
func (e *astIfExpr) exprSpan() Span { return e.span }

type astDotExpr struct {
	target astExpr
	field  string
	span   Span
}

func (*astDotExpr) astExprNode()     {}
func (e *astDotExpr) exprSpan() Span { return e.span }

type astCallExpr struct {
	name string
	args []astExpr
	span Span
}

func (*astCallExpr) astExprNode()     {}
func (e *astCallExpr) exprSpan() Span { return e.span }

type astDivFloorExpr struct {
	dividend astExpr
	divisor  string
	span     Span
}

func (*astDivFloorExpr) astExprNode()     {}
func (e *astDivFloorExpr) exprSpan() Span { return e.span }

type astRecordEntry struct {
	name string
	expr astExpr
	span Span
}

type astConstructExpr struct {
	typeName string
	entries  []astRecordEntry
	span     Span
}

func (*astConstructExpr) astExprNode()     {}
func (e *astConstructExpr) exprSpan() Span { return e.span }
