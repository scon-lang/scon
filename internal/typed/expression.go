package typed

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strings"
)

// Each closure is built only after all operands have passed type and range
// checks. Binding call targets here keeps execution independent of the catalog.
type expr struct {
	result typ
	run    func(frame) any
}

// A frame belongs to one invocation. Import calls share only the evidence log.
// nil is never a SCON value. It stops execution after a failed obligation.
type frame struct {
	input, output any
	log           *execution
}

func unary(t typ, a expr, f func(any) any) expr {
	return expr{t, func(x frame) any {
		v := a.run(x)
		if v == nil {
			return nil
		}
		return f(v)
	}}
}

func binary(t typ, a, b expr, f func(any, any) any) expr {
	return expr{t, func(x frame) any {
		left := a.run(x)
		if left == nil {
			return nil
		}
		right := b.run(x)
		if right == nil {
			return nil
		}
		return f(left, right)
	}}
}

type compiler struct {
	phase   string
	output  typ
	input   typ
	imports map[string]*Contract
	cost    int
}

func accepts(required, actual typ) error {
	union, err := join(required, actual)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(union, required) {
		return errors.New("inferred range exceeds declared bounds")
	}
	return nil
}

func literal(op string, args []any) (expr, error) {
	t := typ{}
	var v any
	switch op {
	case "datetime":
		if !validTime(text(args[0])) {
			return expr{}, errors.New("expected UTC date and whole seconds")
		}
		t, v = dateTime, args[0]
	case "integer", "decimal", "money":
		s := text(args[len(args)-1])
		_, part, _ := strings.Cut(s, ".")
		t.scale = len(part)
		if t.scale > 9 {
			return expr{}, errors.New("literal scale exceeds 9")
		}
		switch op {
		case "integer":
			t.kind = "Integer"
			t.scale = 0
		case "decimal":
			t.kind = "Decimal"
		case "money":
			t.kind = "Money"
			t.tag = text(args[0])
			if !currency.MatchString(t.tag) {
				return expr{}, errors.New("invalid currency literal")
			}
		}
		n, err := units(s, t.scale)
		if err != nil {
			return expr{}, err
		}
		t.lo, t.hi, v = n, n, n
	}
	return expr{t, func(frame) any { return v }}, nil
}

var arities = map[string]int{
	"integer": 1, "decimal": 1, "money": 2, "datetime": 1, "record": 1, "get": 2,
	"call": 2, "is": 2, "if": 3, "and": 2, "ge": 2, "add": 2, "sub": 2, "discount_floor": 2,
}

func (c *compiler) compile(v any) (expr, error) {
	c.cost++
	if v == "input" {
		return expr{c.input, func(x frame) any { return x.input }}, nil
	}
	if v == "output" && (c.phase == "ensures" || c.phase == "invariants") {
		return expr{c.output, func(x frame) any { return x.output }}, nil
	}
	if value, ok := v.(bool); ok {
		return expr{boolean, func(frame) any { return value }}, nil
	}
	a, ok := v.([]any)
	if !ok || len(a) == 0 {
		return expr{}, errors.New("expected expression")
	}
	op, args := text(a[0]), a[1:]
	n, known := arities[op]
	if c.phase != "" {
		if op == "call" {
			return expr{}, errors.New("calls are forbidden in predicates")
		}
		switch op {
		case "not":
			n, known = 1, true
		case "eq", "same_currency":
			n, known = 2, true
		}
	}
	if !known || len(args) != n {
		return expr{}, fmt.Errorf("unknown operation or wrong arity %q", op)
	}
	e, err := c.operation(op, args)
	if err != nil {
		return expr{}, fmt.Errorf("%s: %w", op, err)
	}
	return e, nil
}

func (c *compiler) operation(op string, args []any) (expr, error) {
	switch op {
	case "integer", "decimal", "money", "datetime":
		return literal(op, args)
	case "record":
		fields, _ := args[0].(object)
		if len(fields) == 0 {
			return expr{}, errors.New("expected nonempty field map")
		}
		names := keys(fields)
		t := typ{kind: "Record", fields: map[string]typ{}}
		items := map[string]expr{}
		for _, name := range names {
			if !identifier.MatchString(name) {
				return expr{}, errors.New("invalid record key")
			}
			e, err := c.compile(fields[name])
			if err != nil {
				return expr{}, fmt.Errorf("%s: %w", name, err)
			}
			t.fields[name], items[name] = e.result, e
		}
		return expr{t, func(x frame) any {
			out := object{}
			for _, k := range names {
				out[k] = items[k].run(x)
				if out[k] == nil {
					return nil
				}
			}
			return out
		}}, nil
	case "call":
		name := text(args[0])
		target := c.imports[name]
		if target == nil {
			return expr{}, fmt.Errorf("undeclared import %q", name)
		}
		arg, err := c.compile(args[1])
		if err != nil {
			return expr{}, err
		}
		if err := accepts(target.input, arg.result); err != nil {
			return expr{}, fmt.Errorf("%s input: %w", name, err)
		}
		c.cost += target.cost
		return expr{target.output, func(x frame) any {
			v := arg.run(x)
			if v == nil {
				return nil
			}
			return target.invoke(v, x.log)
		}}, nil
	}
	a, err := c.compile(args[0])
	if err != nil {
		return expr{}, err
	}
	switch op {
	case "get":
		name := text(args[1])
		field, ok := a.result.fields[name]
		if !ok {
			return expr{}, fmt.Errorf("unknown field %q", name)
		}
		return unary(field, a, func(v any) any { return v.(object)[name] }), nil
	case "not":
		if a.result.kind != "Boolean" {
			return expr{}, errors.New("expected boolean")
		}
		return unary(boolean, a, func(v any) any { return !v.(bool) }), nil
	case "is":
		member := text(args[1])
		if a.result.kind != "Enum" || !slices.Contains(a.result.members, member) {
			return expr{}, fmt.Errorf("unknown enum member %q", member)
		}
		return unary(boolean, a, func(v any) any { return v == member }), nil
	}
	b, err := c.compile(args[1])
	if err != nil {
		return expr{}, err
	}
	switch op {
	case "and":
		if a.result.kind != "Boolean" || b.result.kind != "Boolean" {
			return expr{}, errors.New("expected two booleans")
		}
		return expr{boolean, func(x frame) any {
			v := a.run(x)
			if v == nil || v == false {
				return v
			}
			return b.run(x)
		}}, nil
	case "same_currency":
		if a.result.kind != "Money" || b.result.kind != "Money" {
			return expr{}, errors.New("expected two Money values")
		}
		return expr{boolean, func(frame) any { return a.result.tag == b.result.tag }}, nil
	case "if":
		if a.result.kind != "Boolean" {
			return expr{}, errors.New("expected boolean predicate")
		}
		other, err := c.compile(args[2])
		if err != nil {
			return expr{}, err
		}
		union, err := join(b.result, other.result)
		if err != nil {
			return expr{}, err
		}
		return expr{union, func(x frame) any {
			v := a.run(x)
			if v == nil {
				return nil
			}
			if v.(bool) {
				return b.run(x)
			}
			return other.run(x)
		}}, nil
	case "discount_floor":
		return discount(a, b)
	}
	t, err := join(a.result, b.result)
	if err != nil {
		return expr{}, err
	}
	if op == "eq" {
		return binary(boolean, a, b, func(l, r any) any { return reflect.DeepEqual(l, r) }), nil
	}
	if op == "ge" && t.kind == "DateTime" {
		return binary(boolean, a, b, func(l, r any) any { return l.(string) >= r.(string) }), nil
	}
	if !t.numeric() {
		return expr{}, errors.New("expected compatible numeric operands")
	}
	switch op {
	case "ge":
		return binary(boolean, a, b, func(l, r any) any { return l.(int64) >= r.(int64) }), nil
	case "add":
		if a.result.hi > math.MaxInt64-b.result.hi {
			return expr{}, errors.New("possible overflow")
		}
		t.lo, t.hi = a.result.lo+b.result.lo, a.result.hi+b.result.hi
		return binary(t, a, b, func(l, r any) any { return l.(int64) + r.(int64) }), nil
	case "sub":
		if a.result.lo < b.result.hi {
			return expr{}, errors.New("possible negative result")
		}
		t.lo, t.hi = a.result.lo-b.result.hi, a.result.hi-b.result.lo
		return binary(t, a, b, func(l, r any) any { return l.(int64) - r.(int64) }), nil
	}
	return expr{}, errors.New("unexpected operation")
}

func discount(price, rate expr) (expr, error) {
	t := price.result
	denominator := int64(1)
	for range rate.result.scale {
		denominator *= 10
	}
	if t.kind != "Money" || rate.result.kind != "Decimal" || rate.result.hi > denominator {
		return expr{}, errors.New("expected Money and a Decimal bounded by 0 and 1")
	}
	// A wide product is possible even when all inputs and outputs fit int64.
	net := func(x, r int64) int64 {
		product := new(big.Int).Mul(big.NewInt(x), big.NewInt(r))
		return x - product.Quo(product, big.NewInt(denominator)).Int64()
	}
	// x - floor(x*r) is nondecreasing in x and nonincreasing in r.
	t.lo, t.hi = net(t.lo, rate.result.hi), net(t.hi, rate.result.lo)
	return binary(t, price, rate, func(l, r any) any { return net(l.(int64), r.(int64)) }), nil
}
