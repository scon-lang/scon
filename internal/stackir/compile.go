// Package stackir lowers a validated, standalone SCON scalar rule to postfix
// code. The Lean reference compiler does not use this translation.
package stackir

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/scon-lang/scon/internal/typed"
)

const Format = "scon-stack/1"
const MaxBytes = 256 * 1024

// Port describes the numeric units and inclusive limits at a rule boundary.
type Port struct {
	Kind     string `json:"type"`
	Currency string `json:"currency,omitempty"`
	Scale    string `json:"scale,omitempty"`
	Min      string `json:"min"`
	Max      string `json:"max"`
}

type rule struct {
	Input, Output Port
	Expression    any
	Guarantees    map[string]map[string]any
}

// Check binds a predicate to its phase and name.
type Check struct {
	ID   string   `json:"id"`
	Code []string `json:"code"`
}

// Program is the serialized stack format. Validate untrusted bytes before decoding.
type Program struct {
	Format string   `json:"format"`
	Digest string   `json:"contract_sha256"`
	Input  Port     `json:"input"`
	Output Port     `json:"output"`
	Body   []string `json:"body"`
	Checks []Check  `json:"checks"`
}

func read(c *typed.Contract) (rule, error) {
	var r rule
	if c == nil || c.Summary().Specification != typed.GuaranteedSpecification || c.Summary().Contracts != 1 {
		return r, errors.New("requires a standalone Draft 3 contract")
	}
	if err := json.Unmarshal([]byte(c.Source()), &r); err != nil {
		return r, err
	}
	for _, p := range []Port{r.Input, r.Output} {
		switch p.Kind {
		case "Money", "Integer", "Decimal":
		default:
			return r, errors.New("expected numeric input and output")
		}
	}
	return r, nil
}

// Compile serializes the exact artifact that the verifier consumes.
func Compile(c *typed.Contract) ([]byte, error) {
	r, err := read(c)
	if err != nil {
		return nil, err
	}
	ir := Program{Format: Format, Digest: c.Summary().Digest, Input: r.Input, Output: r.Output}
	if _, err = r.emit(r.Expression, &ir.Body); err != nil {
		return nil, fmt.Errorf("body: %w", err)
	}
	for _, phase := range []string{"requires", "ensures", "invariants"} {
		props := r.Guarantees[phase]
		for _, name := range slices.Sorted(maps.Keys(props)) {
			test := Check{ID: phase + "." + name}
			if _, err = r.emit(props[name], &test.Code); err != nil {
				return nil, fmt.Errorf("%s: %w", test.ID, err)
			}
			ir.Checks = append(ir.Checks, test)
		}
	}
	b, err := json.MarshalIndent(ir, "", "  ")
	if err != nil {
		return nil, err
	}
	b = append(b, '\n')
	if err := Validate(c, b); err != nil {
		return nil, err
	}
	return b, nil
}

type valueType struct {
	flag     bool
	currency string
}

var predicate = valueType{flag: true}

// Fixed-point strings were type checked at load time. Retain the exact
// denominator of a rate. No floating point conversion is involved.
func fixed(s string) (string, string) {
	whole, frac, _ := strings.Cut(s, ".")
	n := strings.TrimLeft(whole+frac, "0")
	if n == "" {
		n = "0"
	}
	return "push:" + n, "push:1" + strings.Repeat("0", len(frac))
}

func (r *rule) emit(v any, code *[]string) (valueType, error) {
	add := func(ops ...string) { *code = append(*code, ops...) }
	switch x := v.(type) {
	case bool:
		add(strconv.FormatBool(x))
		return predicate, nil
	case string:
		if x == "input" {
			add(x)
			return valueType{currency: r.Input.Currency}, nil
		}
		if x == "output" {
			add(x)
			return valueType{currency: r.Output.Currency}, nil
		}
	}
	args, ok := v.([]any)
	if !ok || len(args) < 2 {
		return valueType{}, errors.New("invalid expression")
	}
	op := args[0].(string)
	switch op {
	case "integer", "decimal", "money":
		n, _ := fixed(args[len(args)-1].(string))
		add(n)
		if op == "money" {
			return valueType{currency: args[1].(string)}, nil
		}
		return valueType{}, nil
	case "discount_floor":
		rate, ok := args[2].([]any)
		if !ok || rate[0] != "decimal" {
			return valueType{}, errors.New("expected a literal decimal rate")
		}
		price, err := r.emit(args[1], code)
		if err != nil {
			return valueType{}, err
		}
		num, den := fixed(rate[1].(string))
		add("dup", num, "mul", den, "div", "sub")
		return price, nil
	case "if", "ge", "eq", "add", "sub", "not", "and", "same_currency":
	default:
		return valueType{}, fmt.Errorf("unsupported operation %q", op)
	}
	start := len(*code)
	var types [3]valueType
	for i, a := range args[1:] {
		t, err := r.emit(a, code)
		if err != nil {
			return valueType{}, err
		}
		types[i] = t
	}
	switch op {
	case "if":
		add("select")
		return types[1], nil
	case "add", "sub":
		add(op)
		return types[0], nil
	case "eq":
		if types[0].flag {
			add("eq_bool")
		} else {
			add("eq_num")
		}
	case "same_currency":
		// Each Money expression has a statically fixed currency.
		*code = (*code)[:start]
		add(strconv.FormatBool(types[0].currency == types[1].currency))
	default:
		add(op)
	}
	return predicate, nil
}
