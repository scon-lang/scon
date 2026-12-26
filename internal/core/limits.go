package core

// Operational limits of this reader, independent of integer semantics.
// Count expanded calls without constructing the expanded tree. Charge both
// branches because a symbolic backend must lower both, even for constant guards.
const (
	maxTokens          = 65536
	maxExpressionDepth = 128
	maxExpandedNodes   = 100000
)

func checkExpansion(u *astUnit, rules map[string]*astRuleDecl) error {
	remaining := maxExpandedNodes
	var visit func(astExpr, int) error
	visit = func(e astExpr, depth int) error {
		if e == nil {
			return nil
		}
		remaining--
		if depth > maxExpressionDepth || remaining < 0 {
			return diag(e.exprSpan(), "UNSUPPORTED", u.name, "expression depth or expanded work exceeds reader budget")
		}
		child := func(x astExpr) error { return visit(x, depth+1) }
		switch n := e.(type) {
		case *astCallExpr:
			for _, arg := range n.args {
				if err := child(arg); err != nil {
					return err
				}
			}
			if rule := rules[n.name]; rule != nil {
				return child(rule.body)
			}
		case *astParenExpr:
			return child(n.inner)
		case *astUnaryExpr:
			return child(n.arg)
		case *astDotExpr:
			return child(n.target)
		case *astDivFloorExpr:
			return child(n.dividend)
		case *astBinaryExpr:
			if err := child(n.left); err != nil {
				return err
			}
			return child(n.right)
		case *astIfExpr:
			if err := child(n.cond); err != nil {
				return err
			}
			if err := child(n.yes); err != nil {
				return err
			}
			return child(n.no)
		case *astConstructExpr:
			for _, ent := range n.entries {
				if err := child(ent.expr); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, decl := range u.decls {
		var root astExpr
		switch d := decl.(type) {
		case *astStateDecl:
			root = d.init
		case *astInvariantDecl:
			root = d.expr
		case *astRuleDecl:
			root = d.body
		case *astFeatureDecl:
			for _, item := range d.items {
				if err := visit(item.expr, 1); err != nil {
					return err
				}
			}
		}
		if err := visit(root, 1); err != nil {
			return err
		}
	}
	return nil
}
