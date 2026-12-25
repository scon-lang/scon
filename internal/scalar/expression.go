package scalar

import (
	"errors"
	"fmt"
	"math/big"
)

// Only ge returns a predicate. All other nodes return amounts.
type expression struct {
	op      string
	literal *big.Int
	args    []*expression
	nodes   int64
}

func parse(v any, predicate bool) (*expression, error) {
	if s, ok := v.(string); ok {
		if predicate {
			return nil, errors.New("expected ge predicate")
		}
		if s == "input" {
			return &expression{op: s, nodes: 1}, nil
		}
		n, err := decimal(s)
		if err != nil {
			return nil, err
		}
		return &expression{op: "literal", literal: big.NewInt(n), nodes: 1}, nil
	}
	a, ok := v.([]any)
	if !ok || len(a) == 0 {
		return nil, errors.New("expected nonempty operation array")
	}
	op, ok := a[0].(string)
	if !ok || op == "" {
		return nil, errors.New("expected operation name")
	}
	arity := 2
	switch op {
	case "if":
		arity = 3
	case "add", "sub", "div_floor", "ge":
	default:
		return nil, fmt.Errorf("%w: operation %q", ErrUnsupported, op)
	}
	if (op == "ge") != predicate || len(a) != arity+1 {
		return nil, fmt.Errorf("wrong type or arity for %s", op)
	}
	e := &expression{op: op, nodes: 1}
	for i, arg := range a[1:] {
		child, err := parse(arg, op == "if" && i == 0)
		if err != nil {
			return nil, fmt.Errorf("%s argument %d: %w", op, i+1, err)
		}
		e.nodes += child.nodes
		e.args = append(e.args, child)
	}
	if op == "div_floor" && (e.args[1].literal == nil || e.args[1].literal.Sign() == 0) {
		return nil, errors.New("div_floor requires a positive literal divisor")
	}
	return e, nil
}

// Returned values are borrowed. Allocate a fresh receiver for each arithmetic
// operation so the input and constants stay immutable across evaluations.
// A nil result propagates a reachable negative intermediate.
func (e *expression) eval(x *big.Int, steps *[]string) *big.Int {
	switch e.op {
	case "literal":
		return e.literal
	case "input":
		return x
	case "if":
		test := e.args[0]
		a, b := test.args[0].eval(x, steps), test.args[1].eval(x, steps)
		if a == nil || b == nil {
			return nil
		}
		yes := a.Cmp(b) >= 0
		if steps != nil {
			*steps = append(*steps, fmt.Sprintf("%s >= %s = %t", a, b, yes))
		}
		if yes {
			return e.args[1].eval(x, steps)
		}
		return e.args[2].eval(x, steps)
	}
	a, b := e.args[0].eval(x, steps), e.args[1].eval(x, steps)
	if a == nil || b == nil {
		return nil
	}
	z := new(big.Int)
	switch e.op {
	case "add":
		z.Add(a, b)
	case "sub":
		if a.Cmp(b) < 0 {
			return nil
		}
		z.Sub(a, b)
	case "div_floor":
		z.Quo(a, b)
	default:
		panic("invalid compiled amount")
	}
	if steps != nil {
		*steps = append(*steps, fmt.Sprintf("%s(%s, %s) = %s", e.op, a, b, z))
	}
	return z
}
