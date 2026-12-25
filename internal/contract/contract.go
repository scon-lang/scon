// Package contract evaluates pricing policy independently of either implementation.
package contract

import (
	"errors"
	"fmt"
	"io"
	"math/big"

	"go.yaml.in/yaml/v3"
)

// YAML decoders can silently truncate floating-point numbers into integers.
type integer struct{ value int64 }

func (i *integer) UnmarshalYAML(n *yaml.Node) error {
	if n.ShortTag() != "!!int" {
		return fmt.Errorf("line %d: expected an integer", n.Line)
	}
	return n.Decode(&i.value)
}

type document struct {
	Version integer
	Rule    string
	Input   struct {
		Name     string
		Min, Max *integer
	}
	Policy struct {
		Kind                   string
		Threshold              *integer `yaml:"threshold_cents"`
		Numerator, Denominator *integer
	}
	Examples []struct{ Input, Expected *integer }
}

type Contract struct {
	min, max, threshold, numerator, denominator int64
}

func Load(r io.Reader) (*Contract, error) {
	var d document
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("contract: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, errors.New("expected exactly one YAML document")
	}
	p := d.Policy
	if d.Version.value != 1 || d.Rule != "discount" || d.Input.Name != "subtotal_cents" || p.Kind != "subtract_floor_fraction_at_or_above" {
		return nil, errors.New("unsupported contract version, rule, input or policy")
	}
	if d.Input.Min == nil || d.Input.Max == nil || p.Threshold == nil || p.Numerator == nil || p.Denominator == nil {
		return nil, errors.New("missing input bounds or policy parameters")
	}
	c := &Contract{d.Input.Min.value, d.Input.Max.value, p.Threshold.value, p.Numerator.value, p.Denominator.value}
	if c.min < 0 || c.max < c.min || c.threshold < 0 || c.denominator <= 0 || c.numerator < 0 || c.numerator > c.denominator {
		return nil, errors.New("invalid domain, threshold or discount fraction")
	}
	if len(d.Examples) == 0 {
		return nil, errors.New("missing policy examples")
	}
	for i, e := range d.Examples {
		if e.Input == nil || e.Expected == nil {
			return nil, fmt.Errorf("incomplete example %d", i+1)
		}
		got, err := c.Evaluate(e.Input.value)
		if err != nil {
			return nil, err
		}
		if got != e.Expected.value {
			return nil, fmt.Errorf("example at %d expects %d, policy gives %d", e.Input.value, e.Expected.value, got)
		}
	}
	return c, nil
}

func (c *Contract) Evaluate(input int64) (int64, error) {
	if input < c.min || input > c.max {
		return 0, fmt.Errorf("input %d outside [%d, %d]", input, c.min, c.max)
	}
	if input < c.threshold {
		return input, nil
	}
	// The product may exceed int64. The validated fraction keeps the quotient in [0,input].
	var discount big.Int
	discount.Mul(big.NewInt(input), big.NewInt(c.numerator))
	discount.Quo(&discount, big.NewInt(c.denominator))
	return input - discount.Int64(), nil
}
