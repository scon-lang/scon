// Package scalar reads immutable SCON Specification draft 1 artifacts.
// It has no dependency on application code, MCP, or a contract registry.
package scalar

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
)

const (
	MaxBytes      = 65536
	Specification = "scon/draft-1"
	Profile       = "integer-pricing/1"
)

var (
	ErrUnsupported = errors.New("unsupported")
	ErrDomain      = errors.New("outside input domain")
	ruleID         = regexp.MustCompile(`^[a-z][a-z0-9.-]*/[a-z][a-z0-9_-]*$`)
	fieldID        = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

type Contract struct {
	rule, revision, digest, source string
	min, max                       int64
	expr                           *expression
}

func (c *Contract) Rule() string           { return c.rule }
func (c *Contract) Revision() string       { return c.revision }
func (c *Contract) SHA256() string         { return c.digest }
func (c *Contract) Source() string         { return c.source }
func (c *Contract) Domain() (int64, int64) { return c.min, c.max }

func decimal(v any) (int64, error) {
	s, ok := v.(string)
	if ok {
		n, err := strconv.ParseInt(s, 10, 64)
		if err == nil && n >= 0 && strconv.FormatInt(n, 10) == s {
			return n, nil
		}
	}
	return 0, errors.New("expected canonical nonnegative int64 string")
}

func bounds(v any) (int64, int64, error) {
	f, err := object(v, "name", "unit", "min", "max")
	if err != nil {
		return 0, 0, err
	}
	name, _ := f["name"].(string)
	if !fieldID.MatchString(name) || f["unit"] != "cent" {
		return 0, 0, errors.New("invalid field name or unit")
	}
	lo, err := decimal(f["min"])
	if err != nil {
		return 0, 0, err
	}
	hi, err := decimal(f["max"])
	if err != nil || hi < lo {
		return 0, 0, errors.New("invalid upper bound")
	}
	return lo, hi, nil
}

// Load checks structure, declared examples and every in-domain evaluation.
// An error always returns a nil contract.
func Load(data []byte) (*Contract, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("%w: contract exceeds %d bytes", ErrUnsupported, MaxBytes)
	}
	raw, err := decode(data)
	if err != nil {
		return nil, err
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("expected SCON object")
	}
	for key, want := range map[string]string{"specification": Specification, "profile": Profile} {
		got, _ := m[key].(string)
		if got == "" {
			return nil, fmt.Errorf("missing or invalid %s", key)
		}
		if got != want {
			return nil, fmt.Errorf("%w: %s %q", ErrUnsupported, key, got)
		}
	}
	_, err = object(m, "specification", "profile", "rule", "revision", "description", "input", "output", "expression", "examples")
	if err != nil {
		return nil, err
	}
	rule, _ := m["rule"].(string)
	desc, _ := m["description"].(string)
	rev, err := decimal(m["revision"])
	if !ruleID.MatchString(rule) || len(rule) > 128 || desc == "" || err != nil || rev == 0 {
		return nil, errors.New("invalid rule, revision or description")
	}
	lo, hi, err := bounds(m["input"])
	if err != nil {
		return nil, fmt.Errorf("input: %w", err)
	}
	outMin, outMax, err := bounds(m["output"])
	if err != nil {
		return nil, fmt.Errorf("output: %w", err)
	}
	expr, err := parse(m["expression"], false)
	if err != nil {
		return nil, fmt.Errorf("expression: %w", err)
	}
	// Check span before adding one. The upper endpoint may be MaxInt64.
	if hi-lo > 1000000 || (hi-lo+1)*expr.nodes > 32000000 {
		return nil, fmt.Errorf("%w: enumeration budget exceeded", ErrUnsupported)
	}
	c := &Contract{rule: rule, revision: m["revision"].(string), digest: fmt.Sprintf("%x", sha256.Sum256(data)), source: string(data), min: lo, max: hi, expr: expr}
	if err := c.examples(m["examples"]); err != nil {
		return nil, err
	}
	for x := lo; ; x++ {
		y := expr.eval(big.NewInt(x), nil)
		if y == nil {
			return nil, fmt.Errorf("negative intermediate at input %d", x)
		}
		if !y.IsInt64() || y.Int64() < outMin || y.Int64() > outMax {
			return nil, fmt.Errorf("output outside bounds at input %d", x)
		}
		if x == hi {
			break
		}
	}
	return c, nil
}

func (c *Contract) examples(v any) error {
	items, ok := v.([]any)
	if !ok || len(items) == 0 {
		return errors.New("expected nonempty examples")
	}
	seen := map[int64]bool{}
	for i, item := range items {
		ex, err := object(item, "input", "expected")
		if err != nil {
			return fmt.Errorf("example %d: %w", i+1, err)
		}
		x, err := decimal(ex["input"])
		if err != nil || x < c.min || x > c.max || seen[x] {
			return fmt.Errorf("example %d: invalid, duplicate or out-of-domain input", i+1)
		}
		seen[x] = true
		want, err := decimal(ex["expected"])
		actual := c.expr.eval(big.NewInt(x), nil)
		if err != nil || actual == nil || !actual.IsInt64() || actual.Int64() != want {
			return fmt.Errorf("example %d conflicts with rule at input %d", i+1, x)
		}
	}
	return nil
}

func (c *Contract) Evaluate(x int64) (int64, error) {
	y, _, err := c.evaluate(x, false)
	return y, err
}

func (c *Contract) Explain(x int64) (int64, []string, error) {
	return c.evaluate(x, true)
}

func (c *Contract) evaluate(x int64, trace bool) (int64, []string, error) {
	if x < c.min || x > c.max {
		return 0, nil, ErrDomain
	}
	var steps *[]string
	if trace {
		steps = &[]string{}
	}
	y := c.expr.eval(big.NewInt(x), steps).Int64()
	if trace {
		return y, *steps, nil
	}
	return y, nil, nil
}
