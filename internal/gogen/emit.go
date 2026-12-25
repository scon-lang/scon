package gogen

import (
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"strconv"
	"strings"

	"github.com/scon-lang/scon/internal/emit"
	"github.com/scon-lang/scon/internal/stackir"
)

type emitter struct {
	strings.Builder
	discount  bool
	temporary int
}

type value struct {
	expr ast.Expr
	flag bool
}

func number(n string) ast.Expr {
	return &ast.BasicLit{Kind: token.INT, Value: n}
}

func negate(x ast.Expr) ast.Expr {
	switch v := x.(type) {
	case *ast.UnaryExpr:
		if v.Op == token.NOT {
			return v.X
		}
	case *ast.BinaryExpr:
		switch v.Op {
		case token.GEQ:
			return &ast.BinaryExpr{X: v.X, Op: token.LSS, Y: v.Y}
		case token.EQL:
			return &ast.BinaryExpr{X: v.X, Op: token.NEQ, Y: v.Y}
		case token.NEQ:
			return &ast.BinaryExpr{X: v.X, Op: token.EQL, Y: v.Y}
		case token.LSS:
			return &ast.BinaryExpr{X: v.X, Op: token.GEQ, Y: v.Y}
		case token.LOR:
			return &ast.BinaryExpr{X: negate(v.X), Op: token.LAND, Y: negate(v.Y)}
		}
	}
	return &ast.UnaryExpr{Op: token.NOT, X: x}
}

func (e *emitter) writeExpr(x ast.Expr) error {
	return format.Node(&e.Builder, token.NewFileSet(), x)
}

// A select creates one local, even when nested. Both arms are pure and
// range-checked. Use the final body selection to assign output directly.
func (e *emitter) selectValue(cond, yes, no value, output bool) (value, error) {
	if id, ok := no.expr.(*ast.Ident); ok && id.Name == "true" {
		// A conditional guarantee with a true fallback is an implication.
		return value{&ast.BinaryExpr{X: negate(cond.expr), Op: token.LOR, Y: yes.expr}, true}, nil
	}
	name, kind := "output", "int64"
	if !output {
		e.temporary++
		name = "choice" + strconv.Itoa(e.temporary)
	}
	if yes.flag {
		kind = "bool"
	}
	fmt.Fprintf(e, "var %s %s\nif ", name, kind)
	if err := e.writeExpr(cond.expr); err != nil {
		return value{}, err
	}
	fmt.Fprintf(e, " {\n%s = ", name)
	if err := e.writeExpr(yes.expr); err != nil {
		return value{}, err
	}
	fmt.Fprintf(e, "\n} else {\n%s = ", name)
	if err := e.writeExpr(no.expr); err != nil {
		return value{}, err
	}
	e.WriteString("\n}\n")
	return value{ast.NewIdent(name), yes.flag}, nil
}

var binary = map[string]token.Token{
	"add": token.ADD, "sub": token.SUB, "ge": token.GEQ,
	"eq_num": token.EQL, "eq_bool": token.EQL, "and": token.LAND,
}

// Only called on stack-validated, compiler-matched code. Stack cells hold
// Go expressions during generation. The emitted function needs no interpreter.
func (e *emitter) expression(code []string, body bool) (ast.Expr, error) {
	var stack []value
	pop := func() value {
		n := len(stack) - 1
		x := stack[n]
		stack = stack[:n]
		return x
	}
	for i := 0; i < len(code); i++ {
		op := code[i]
		var v value
		switch op {
		case "true", "false", "input", "output":
			v = value{ast.NewIdent(op), op == "true" || op == "false"}
		case "not":
			v = value{negate(pop().expr), true}
		case "select":
			no, yes, cond := pop(), pop(), pop()
			next, err := e.selectValue(cond, yes, no, body && i == len(code)-1)
			if err != nil {
				return nil, err
			}
			v = next
		case "dup":
			// The only wide intermediate in this profile is the discount
			// product. Never translate an isolated multiply to int64.
			r, d, err := emit.Discount(code[i:])
			if err != nil {
				return nil, err
			}
			e.discount = true
			v.expr = &ast.CallExpr{Fun: ast.NewIdent("discountFloor"), Args: []ast.Expr{pop().expr, number(r), number(d)}}
			i += 5
		default:
			if n, ok := strings.CutPrefix(op, "push:"); ok {
				v.expr = number(n)
			} else if tok, ok := binary[op]; ok {
				right, left := pop(), pop()
				v.expr = &ast.BinaryExpr{X: left.expr, Op: tok, Y: right.expr}
				v.flag = op != "add" && op != "sub"
			} else {
				return nil, fmt.Errorf("unsupported IR instruction %q", op)
			}
		}
		stack = append(stack, v)
	}
	if len(stack) != 1 || stack[0].flag == body {
		return nil, errors.New("unexpected result type or stack height")
	}
	return stack[0].expr, nil
}

func (e *emitter) body(code []string) error {
	body, err := e.expression(code, true)
	if err != nil {
		return err
	}
	if id, ok := body.(*ast.Ident); ok && id.Name == "output" {
		return nil
	}
	e.WriteString("var output int64 = ")
	if err := e.writeExpr(body); err != nil {
		return err
	}
	e.WriteString("\n")
	return nil
}

func (e *emitter) check(check stackir.Check, status string) error {
	p, err := e.expression(check.Code, false)
	if err != nil {
		return err
	}
	if id, ok := p.(*ast.Ident); ok && id.Name == "true" {
		fmt.Fprintf(e, "// %s is statically true.\n", check.ID)
		return nil
	}
	e.WriteString("if ")
	if err := e.writeExpr(negate(p)); err != nil {
		return err
	}
	fmt.Fprintf(e, " {\nreturn Decision{Status:%q,FailedCheck:%q}\n}\n", status, check.ID)
	return nil
}
