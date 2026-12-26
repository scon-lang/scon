package core

type parser struct {
	tokens        []token
	pos           int
	ignoreNLDepth int
	depth         int
}

func parse(raw []byte) (*astUnit, error) {
	toks, err := tokenize(raw)
	if err != nil {
		return nil, err
	}
	p := &parser{tokens: toks}
	return p.parseUnit()
}

func (p *parser) skipIgnoredNL() {
	if p.ignoreNLDepth > 0 {
		for p.tokens[p.pos].kind == tokNL {
			p.pos++
		}
	}
}

func (p *parser) peek() token {
	p.skipIgnoredNL()
	return p.tokens[p.pos]
}

func (p *parser) eat(kind tokenKind) (token, error) {
	tok := p.peek()
	if tok.kind != kind {
		return token{}, diag(tok.span, "SYNTAX_ERROR", "", "expected %s, got %s (%q)", kind, tok.kind, tok.text)
	}
	p.pos++
	return tok, nil
}

func (p *parser) skipLines() {
	for p.tokens[p.pos].kind == tokNL {
		p.pos++
	}
}

func (p *parser) eatEnd() error {
	tok := p.tokens[p.pos]
	if tok.kind == tokNL {
		p.skipLines()
		return nil
	}
	if tok.kind == "}" {
		return nil
	}
	return diag(tok.span, "SYNTAX_ERROR", "", "expected newline or '}' to end item, got %s", tok.kind)
}

func (p *parser) parseUnit() (*astUnit, error) {
	p.skipLines()
	if p.peek().kind != "scon" {
		tok := p.peek()
		return nil, diag(tok.span, "MISSING_HEADER", "", "missing native 'scon' version header")
	}
	headerTok, _ := p.eat("scon")
	verTok, err := p.eat(tokVersion)
	if err != nil {
		return nil, err
	}
	if verTok.text != "0.1" {
		return nil, diag(verTok.span, "UNSUPPORTED_VERSION", "", "unsupported scon version %q", verTok.text)
	}
	if p.tokens[p.pos].kind != tokNL {
		tok := p.tokens[p.pos]
		return nil, diag(tok.span, "SYNTAX_ERROR", "", "newline required after version header")
	}
	p.skipLines()

	if _, err := p.eat("system"); err != nil {
		return nil, err
	}
	nameTok, err := p.eat(tokName)
	if err != nil {
		return nil, err
	}
	if _, err := p.eat("{"); err != nil {
		return nil, err
	}
	p.skipLines()

	var decls []astDecl
	for p.peek().kind != "}" {
		d, err := p.parseDeclaration()
		if err != nil {
			return nil, err
		}
		decls = append(decls, d)
		if err := p.eatEnd(); err != nil {
			return nil, err
		}
	}
	if len(decls) == 0 {
		return nil, diag(nameTok.span, "SYNTAX_ERROR", nameTok.text, "system must contain at least one declaration")
	}
	if _, err := p.eat("}"); err != nil {
		return nil, err
	}
	p.skipLines()
	if _, err := p.eat(tokEOF); err != nil {
		return nil, err
	}
	return &astUnit{
		version: verTok.text,
		name:    nameTok.text,
		span:    headerTok.span,
		decls:   decls,
	}, nil
}

func (p *parser) parseDeclaration() (astDecl, error) {
	tok := p.peek()
	switch tok.kind {
	case "enum":
		return p.parseEnum()
	case "record":
		return p.parseRecord()
	case "state":
		return p.parseState()
	case "rule":
		return p.parseRule()
	case "invariant", "step":
		return p.parseInvariant()
	case "relation", "feature":
		return p.parseFeature()
	default:
		return nil, diag(tok.span, "SYNTAX_ERROR", "", "unexpected declaration starting with %s", tok.kind)
	}
}

func (p *parser) parseEnum() (*astEnumDecl, error) {
	kw, _ := p.eat("enum")
	nameTok, err := p.eat(tokName)
	if err != nil {
		return nil, err
	}
	if _, err := p.eat("{"); err != nil {
		return nil, err
	}
	p.ignoreNLDepth++
	defer func() { p.ignoreNLDepth-- }()

	first, err := p.eat(tokName)
	if err != nil {
		return nil, err
	}
	cases := []string{first.text}
	for p.peek().kind == "," {
		_, _ = p.eat(",")
		next, err := p.eat(tokName)
		if err != nil {
			return nil, err
		}
		cases = append(cases, next.text)
	}
	if _, err := p.eat("}"); err != nil {
		return nil, err
	}
	return &astEnumDecl{name: nameTok.text, cases: cases, span: kw.span}, nil
}

func (p *parser) parseRecord() (*astRecordDecl, error) {
	kw, _ := p.eat("record")
	nameTok, err := p.eat(tokName)
	if err != nil {
		return nil, err
	}
	if _, err := p.eat("{"); err != nil {
		return nil, err
	}
	p.ignoreNLDepth++
	defer func() { p.ignoreNLDepth-- }()

	first, err := p.parseField()
	if err != nil {
		return nil, err
	}
	fields := []astField{first}
	for p.peek().kind == "," {
		_, _ = p.eat(",")
		f, err := p.parseField()
		if err != nil {
			return nil, err
		}
		fields = append(fields, f)
	}
	if _, err := p.eat("}"); err != nil {
		return nil, err
	}
	return &astRecordDecl{name: nameTok.text, fields: fields, span: kw.span}, nil
}

func (p *parser) parseField() (astField, error) {
	nameTok, err := p.eat(tokName)
	if err != nil {
		return astField{}, err
	}
	if _, err := p.eat(":"); err != nil {
		return astField{}, err
	}
	dom, err := p.parseDomain()
	if err != nil {
		return astField{}, err
	}
	return astField{name: nameTok.text, domain: dom, span: nameTok.span}, nil
}

func (p *parser) parseDomain() (astDomain, error) {
	tok := p.peek()
	switch tok.kind {
	case "Bool":
		_, _ = p.eat("Bool")
		return astDomain{kind: "boolean", span: tok.span}, nil
	case "Int":
		_, _ = p.eat("Int")
		if _, err := p.eat("["); err != nil {
			return astDomain{}, err
		}
		p.ignoreNLDepth++
		defer func() { p.ignoreNLDepth-- }()
		lo, err := p.eat(tokInt)
		if err != nil {
			return astDomain{}, err
		}
		if _, err := p.eat(".."); err != nil {
			return astDomain{}, err
		}
		hi, err := p.eat(tokInt)
		if err != nil {
			return astDomain{}, err
		}
		if _, err := p.eat("]"); err != nil {
			return astDomain{}, err
		}
		return astDomain{kind: "interval", lo: lo.text, hi: hi.text, span: tok.span}, nil
	case tokName:
		_, _ = p.eat(tokName)
		return astDomain{kind: "named", name: tok.text, span: tok.span}, nil
	default:
		return astDomain{}, diag(tok.span, "SYNTAX_ERROR", "", "expected domain, got %s", tok.kind)
	}
}

func (p *parser) parseCarrier() (astCarrier, error) {
	tok := p.peek()
	switch tok.kind {
	case "Bool":
		_, _ = p.eat("Bool")
		return astCarrier{kind: "boolean", span: tok.span}, nil
	case "Int":
		_, _ = p.eat("Int")
		return astCarrier{kind: "integer", span: tok.span}, nil
	case tokName:
		_, _ = p.eat(tokName)
		return astCarrier{kind: "named", name: tok.text, span: tok.span}, nil
	default:
		return astCarrier{}, diag(tok.span, "SYNTAX_ERROR", "", "expected carrier, got %s", tok.kind)
	}
}

func (p *parser) parseState() (*astStateDecl, error) {
	kw, _ := p.eat("state")
	f, err := p.parseField()
	if err != nil {
		return nil, err
	}
	if _, err := p.eat("="); err != nil {
		return nil, err
	}
	initExpr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	return &astStateDecl{name: f.name, domain: f.domain, init: initExpr, span: kw.span}, nil
}

func (p *parser) parseRule() (*astRuleDecl, error) {
	kw, _ := p.eat("rule")
	nameTok, err := p.eat(tokName)
	if err != nil {
		return nil, err
	}
	if _, err := p.eat("("); err != nil {
		return nil, err
	}
	p.ignoreNLDepth++
	var formals []astFormal
	if p.peek().kind != ")" {
		for {
			fName, err := p.eat(tokName)
			if err != nil {
				p.ignoreNLDepth--
				return nil, err
			}
			if _, err := p.eat(":"); err != nil {
				p.ignoreNLDepth--
				return nil, err
			}
			car, err := p.parseCarrier()
			if err != nil {
				p.ignoreNLDepth--
				return nil, err
			}
			formals = append(formals, astFormal{name: fName.text, carrier: car, span: fName.span})
			if p.peek().kind != "," {
				break
			}
			_, _ = p.eat(",")
		}
	}
	if _, err := p.eat(")"); err != nil {
		p.ignoreNLDepth--
		return nil, err
	}
	p.ignoreNLDepth--

	if _, err := p.eat("->"); err != nil {
		return nil, err
	}
	retCar, err := p.parseCarrier()
	if err != nil {
		return nil, err
	}
	if _, err := p.eat("="); err != nil {
		return nil, err
	}
	body, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	return &astRuleDecl{
		name:    nameTok.text,
		formals: formals,
		carrier: retCar,
		body:    body,
		span:    kw.span,
	}, nil
}

func (p *parser) parseInvariant() (*astInvariantDecl, error) {
	kw := p.peek()
	_, _ = p.eat(kw.kind)
	labelTok, err := p.eat(tokName)
	if err != nil {
		return nil, err
	}
	if _, err := p.eat(":"); err != nil {
		return nil, err
	}
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	return &astInvariantDecl{
		kind:  string(kw.kind),
		label: labelTok.text,
		expr:  expr,
		span:  kw.span,
	}, nil
}

func (p *parser) parseFeature() (*astFeatureDecl, error) {
	start := p.peek().span
	isRel := false
	if p.peek().kind == "relation" {
		_, _ = p.eat("relation")
		isRel = true
	}
	if _, err := p.eat("feature"); err != nil {
		return nil, err
	}
	nameTok, err := p.eat(tokName)
	if err != nil {
		return nil, err
	}
	if _, err := p.eat("("); err != nil {
		return nil, err
	}
	p.ignoreNLDepth++
	var inputs []astField
	if p.peek().kind != ")" {
		for {
			f, err := p.parseField()
			if err != nil {
				p.ignoreNLDepth--
				return nil, err
			}
			inputs = append(inputs, f)
			if p.peek().kind != "," {
				break
			}
			_, _ = p.eat(",")
		}
	}
	if _, err := p.eat(")"); err != nil {
		p.ignoreNLDepth--
		return nil, err
	}
	p.ignoreNLDepth--

	resType := astDomain{kind: "unit", span: nameTok.span}
	if p.peek().kind == "->" {
		_, _ = p.eat("->")
		resType, err = p.parseDomain()
		if err != nil {
			return nil, err
		}
	}
	if _, err := p.eat("{"); err != nil {
		return nil, err
	}
	p.skipLines()

	var items []astItem
	for p.peek().kind != "}" {
		it, err := p.parseItem()
		if err != nil {
			return nil, err
		}
		items = append(items, it)
		if err := p.eatEnd(); err != nil {
			return nil, err
		}
	}
	if len(items) == 0 {
		return nil, diag(nameTok.span, "SYNTAX_ERROR", nameTok.text, "feature must contain at least one item")
	}
	if _, err := p.eat("}"); err != nil {
		return nil, err
	}
	return &astFeatureDecl{
		relation:   isRel,
		name:       nameTok.text,
		inputs:     inputs,
		resultType: resType,
		items:      items,
		span:       start,
	}, nil
}

func (p *parser) parseItem() (astItem, error) {
	tok := p.peek()
	switch tok.kind {
	case "assume", "requires", "ensures":
		_, _ = p.eat(tok.kind)
		labelTok, err := p.eat(tokName)
		if err != nil {
			return astItem{}, err
		}
		if _, err := p.eat(":"); err != nil {
			return astItem{}, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return astItem{}, err
		}
		return astItem{kind: string(tok.kind), label: labelTok.text, expr: expr, span: tok.span}, nil
	case "next":
		_, _ = p.eat("next")
		fieldTok, err := p.eat(tokName)
		if err != nil {
			return astItem{}, err
		}
		if _, err := p.eat("="); err != nil {
			return astItem{}, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return astItem{}, err
		}
		return astItem{kind: "next", name: fieldTok.text, expr: expr, span: tok.span}, nil
	case "result":
		_, _ = p.eat("result")
		if _, err := p.eat("="); err != nil {
			return astItem{}, err
		}
		expr, err := p.parseExpr()
		if err != nil {
			return astItem{}, err
		}
		return astItem{kind: "result", expr: expr, span: tok.span}, nil
	case "changes", "unchanged":
		_, _ = p.eat(tok.kind)
		first, err := p.eat(tokName)
		if err != nil {
			return astItem{}, err
		}
		names := []string{first.text}
		for p.peek().kind == "," {
			_, _ = p.eat(",")
			next, err := p.eat(tokName)
			if err != nil {
				return astItem{}, err
			}
			names = append(names, next.text)
		}
		return astItem{kind: string(tok.kind), names: names, span: tok.span}, nil
	default:
		return astItem{}, diag(tok.span, "SYNTAX_ERROR", "", "unexpected feature item %s", tok.kind)
	}
}

func (p *parser) parseExpr() (astExpr, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxExpressionDepth {
		return nil, diag(p.peek().span, "UNSUPPORTED", "", "expression nesting exceeds reader budget")
	}
	if p.peek().kind == "if" {
		kw, _ := p.eat("if")
		cond, err := p.parseIff()
		if err != nil {
			return nil, err
		}
		if _, err := p.eat("then"); err != nil {
			return nil, err
		}
		yes, err := p.parseIff()
		if err != nil {
			return nil, err
		}
		if _, err := p.eat("else"); err != nil {
			return nil, err
		}
		no, err := p.parseIff()
		if err != nil {
			return nil, err
		}
		return &astIfExpr{cond: cond, yes: yes, no: no, span: kw.span}, nil
	}
	return p.parseIff()
}

func (p *parser) parseIff() (astExpr, error) {
	left, err := p.parseImplication()
	if err != nil {
		return nil, err
	}
	if p.peek().kind == "<=>" {
		opTok, _ := p.eat("<=>")
		right, err := p.parseImplication()
		if err != nil {
			return nil, err
		}
		if p.peek().kind == "<=>" {
			return nil, diag(p.peek().span, "SYNTAX_ERROR", "", "'<=>' cannot be chained")
		}
		return &astBinaryExpr{op: "iff", left: left, right: right, span: opTok.span}, nil
	}
	return left, nil
}

func (p *parser) parseImplication() (astExpr, error) {
	left, err := p.parseDisjunction()
	if err != nil {
		return nil, err
	}
	if p.peek().kind == "=>" {
		opTok, _ := p.eat("=>")
		right, err := p.parseImplication()
		if err != nil {
			return nil, err
		}
		return &astBinaryExpr{op: "implies", left: left, right: right, span: opTok.span}, nil
	}
	return left, nil
}

func (p *parser) parseDisjunction() (astExpr, error) {
	node, err := p.parseConjunction()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == "or" {
		opTok, _ := p.eat("or")
		right, err := p.parseConjunction()
		if err != nil {
			return nil, err
		}
		node = &astBinaryExpr{op: "or", left: node, right: right, span: opTok.span}
	}
	return node, nil
}

func (p *parser) parseConjunction() (astExpr, error) {
	node, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == "and" {
		opTok, _ := p.eat("and")
		right, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		node = &astBinaryExpr{op: "and", left: node, right: right, span: opTok.span}
	}
	return node, nil
}

func isComparisonOp(k tokenKind) bool {
	switch k {
	case "==", "!=", "<", "<=", ">", ">=":
		return true
	default:
		return false
	}
}

func (p *parser) parseComparison() (astExpr, error) {
	left, err := p.parseSum()
	if err != nil {
		return nil, err
	}
	if isComparisonOp(p.peek().kind) {
		opTok, _ := p.eat(p.peek().kind)
		right, err := p.parseSum()
		if err != nil {
			return nil, err
		}
		if isComparisonOp(p.peek().kind) {
			return nil, diag(p.peek().span, "SYNTAX_ERROR", "", "comparisons cannot be chained")
		}
		return &astBinaryExpr{op: string(opTok.kind), left: left, right: right, span: opTok.span}, nil
	}
	return left, nil
}

func (p *parser) parseSum() (astExpr, error) {
	node, err := p.parseProduct()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == "+" || p.peek().kind == "-" {
		opTok, _ := p.eat(p.peek().kind)
		right, err := p.parseProduct()
		if err != nil {
			return nil, err
		}
		op := "add"
		if opTok.kind == "-" {
			op = "sub"
		}
		node = &astBinaryExpr{op: op, left: node, right: right, span: opTok.span}
	}
	return node, nil
}

func (p *parser) parseProduct() (astExpr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	if p.peek().kind == "*" {
		opTok, _ := p.eat("*")
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		if p.peek().kind == "*" {
			return nil, diag(p.peek().span, "SYNTAX_ERROR", "", "multiplication cannot be chained")
		}
		return &astBinaryExpr{op: "mul", left: left, right: right, span: opTok.span}, nil
	}
	return left, nil
}

func (p *parser) parseUnary() (astExpr, error) {
	if p.peek().kind == "not" {
		kw, _ := p.eat("not")
		arg, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &astUnaryExpr{op: "not", arg: arg, span: kw.span}, nil
	}
	return p.parseProjection()
}

func (p *parser) parseProjection() (astExpr, error) {
	node, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == "." {
		dotTok, _ := p.eat(".")
		fieldTok, err := p.eat(tokName)
		if err != nil {
			return nil, err
		}
		node = &astDotExpr{target: node, field: fieldTok.text, span: dotTok.span}
	}
	return node, nil
}

func (p *parser) parseAtom() (astExpr, error) {
	tok := p.peek()
	switch tok.kind {
	case tokInt:
		_, _ = p.eat(tokInt)
		return &astIntExpr{value: tok.text, span: tok.span}, nil
	case "true":
		_, _ = p.eat("true")
		return &astBoolExpr{value: true, span: tok.span}, nil
	case "false":
		_, _ = p.eat("false")
		return &astBoolExpr{value: false, span: tok.span}, nil
	case "result":
		_, _ = p.eat("result")
		return &astResultExpr{span: tok.span}, nil
	case "pre", "post":
		_, _ = p.eat(tok.kind)
		if _, err := p.eat("."); err != nil {
			return nil, err
		}
		fieldTok, err := p.eat(tokName)
		if err != nil {
			return nil, err
		}
		return &astStateRefExpr{phase: string(tok.kind), name: fieldTok.text, span: tok.span}, nil
	case "div_floor":
		_, _ = p.eat("div_floor")
		if _, err := p.eat("("); err != nil {
			return nil, err
		}
		p.ignoreNLDepth++
		dividend, err := p.parseExpr()
		if err != nil {
			p.ignoreNLDepth--
			return nil, err
		}
		if _, err := p.eat(","); err != nil {
			p.ignoreNLDepth--
			return nil, err
		}
		divTok, err := p.eat(tokInt)
		if err != nil {
			p.ignoreNLDepth--
			return nil, err
		}
		if _, err := p.eat(")"); err != nil {
			p.ignoreNLDepth--
			return nil, err
		}
		p.ignoreNLDepth--
		return &astDivFloorExpr{dividend: dividend, divisor: divTok.text, span: tok.span}, nil
	case "(":
		_, _ = p.eat("(")
		p.ignoreNLDepth++
		inner, err := p.parseExpr()
		if err != nil {
			p.ignoreNLDepth--
			return nil, err
		}
		if _, err := p.eat(")"); err != nil {
			p.ignoreNLDepth--
			return nil, err
		}
		p.ignoreNLDepth--
		return &astParenExpr{inner: inner, span: tok.span}, nil
	case tokName:
		nameTok, _ := p.eat(tokName)
		if p.peek().kind == "(" {
			_, _ = p.eat("(")
			p.ignoreNLDepth++
			var args []astExpr
			if p.peek().kind != ")" {
				for {
					a, err := p.parseExpr()
					if err != nil {
						p.ignoreNLDepth--
						return nil, err
					}
					args = append(args, a)
					if p.peek().kind != "," {
						break
					}
					_, _ = p.eat(",")
				}
			}
			if _, err := p.eat(")"); err != nil {
				p.ignoreNLDepth--
				return nil, err
			}
			p.ignoreNLDepth--
			return &astCallExpr{name: nameTok.text, args: args, span: nameTok.span}, nil
		}
		if p.peek().kind == "{" {
			_, _ = p.eat("{")
			p.ignoreNLDepth++
			var entries []astRecordEntry
			for {
				fTok, err := p.eat(tokName)
				if err != nil {
					p.ignoreNLDepth--
					return nil, err
				}
				if _, err := p.eat("="); err != nil {
					p.ignoreNLDepth--
					return nil, err
				}
				e, err := p.parseExpr()
				if err != nil {
					p.ignoreNLDepth--
					return nil, err
				}
				entries = append(entries, astRecordEntry{name: fTok.text, expr: e, span: fTok.span})
				if p.peek().kind != "," {
					break
				}
				_, _ = p.eat(",")
			}
			if _, err := p.eat("}"); err != nil {
				p.ignoreNLDepth--
				return nil, err
			}
			p.ignoreNLDepth--
			return &astConstructExpr{typeName: nameTok.text, entries: entries, span: nameTok.span}, nil
		}
		return &astIdentExpr{name: nameTok.text, span: nameTok.span}, nil
	default:
		return nil, diag(tok.span, "SYNTAX_ERROR", "", "unexpected token %s (%q)", tok.kind, tok.text)
	}
}
