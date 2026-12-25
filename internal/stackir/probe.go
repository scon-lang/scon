package stackir

import (
	"encoding/json"
	"math/big"
	"strconv"
	"strings"

	"github.com/scon-lang/scon/internal/typed"
)

// Witness is a proposal in integer coefficients. The Lean checker must
// confirm both results and the inequality before it is published.
type Witness struct {
	Input    string `json:"input_coefficient"`
	Source   string `json:"scon_coefficient"`
	Target   string `json:"ir_body_coefficient"`
	Rejected string `json:"ir_first_failed_check,omitempty"`
}

// Probe tries nearby numeric boundaries only. No match is never a proof.
func Probe(c *typed.Contract, data []byte) *Witness {
	if Validate(c, data) != nil {
		return nil
	}
	var candidate, expected Program
	standard, err := Compile(c)
	if err != nil || json.Unmarshal(data, &candidate) != nil || json.Unmarshal(standard, &expected) != nil {
		return nil
	}
	p := candidate.Input
	lo, _ := strconv.ParseUint(strings.ReplaceAll(p.Min, ".", ""), 10, 64)
	hi, _ := strconv.ParseUint(strings.ReplaceAll(p.Max, ".", ""), 10, 64)
	points := []uint64{lo, hi}
	addConstants := func(code []string) {
		for _, op := range code {
			if s, ok := strings.CutPrefix(op, "push:"); ok {
				n, _ := strconv.ParseUint(s, 10, 63)
				points = append(points, n, n+1)
				if n > 0 {
					points = append(points, n-1)
				}
			}
		}
	}
	addConstants(expected.Body)
	addConstants(candidate.Body)
	for _, img := range []Program{expected, candidate} {
		for _, check := range img.Checks {
			addConstants(check.Code)
		}
	}
	seen := map[uint64]bool{}
	for _, n := range points {
		if n < lo || n > hi || seen[n] {
			continue
		}
		if len(seen) >= 64 {
			break
		}
		seen[n] = true
		x := strconv.FormatUint(n, 10)
		value := x
		if scale, _ := strconv.Atoi(p.Scale); scale > 0 {
			if len(value) <= scale {
				value = strings.Repeat("0", scale+1-len(value)) + value
			}
			i := len(value) - scale
			value = value[:i] + "." + value[i:]
		}
		var in any = value
		if p.Kind == "Money" {
			in = map[string]string{"amount": value, "currency": p.Currency}
		}
		raw, _ := json.Marshal(in)
		d, err := c.Evaluate(raw)
		if err != nil || d.Status != "OK" {
			continue
		}
		output := d.Output
		if candidate.Output.Kind == "Money" {
			output = output.(map[string]any)["amount"]
		}
		want, _ := new(big.Int).SetString(strings.ReplaceAll(output.(string), ".", ""), 10)
		arg := new(big.Int).SetUint64(n)
		got := run(candidate.Body, arg, nil)
		if got == nil {
			continue
		}
		w := &Witness{Input: x, Source: want.String(), Target: got.String()}
		for _, check := range candidate.Checks {
			pass := run(check.Code, arg, got)
			if pass == nil {
				return nil
			}
			if pass.Sign() == 0 {
				w.Rejected = check.ID
				return w
			}
		}
		if got.Cmp(want) != 0 {
			return w
		}
	}
	return nil
}

// The stack has already been checked by validateCode. Represent booleans as
// zero and one for this diagnostic execution. Never mutate borrowed values.
func run(code []string, x, y *big.Int) *big.Int {
	var stack []*big.Int
	pop := func() *big.Int {
		n := len(stack) - 1
		v := stack[n]
		stack = stack[:n]
		return v
	}
	flag := func(b bool) *big.Int {
		if b {
			return big.NewInt(1)
		}
		return big.NewInt(0)
	}
	for _, op := range code {
		var z *big.Int
		switch op {
		case "input":
			z = x
		case "output":
			z = y
		case "dup":
			z = stack[len(stack)-1]
		case "true", "false":
			z = flag(op == "true")
		case "not":
			z = flag(pop().Sign() == 0)
		case "select":
			no, yes, p := pop(), pop(), pop()
			z = no
			if p.Sign() != 0 {
				z = yes
			}
		default:
			if s, ok := strings.CutPrefix(op, "push:"); ok {
				z, _ = new(big.Int).SetString(s, 10)
			} else {
				b, a := pop(), pop()
				switch op {
				case "ge":
					z = flag(a.Cmp(b) >= 0)
				case "eq_num", "eq_bool":
					z = flag(a.Cmp(b) == 0)
				case "and":
					z = flag(a.Sign() != 0 && b.Sign() != 0)
				case "add":
					z = new(big.Int).Add(a, b)
				case "sub":
					z = new(big.Int).Sub(a, b)
				case "mul":
					z = new(big.Int).Mul(a, b)
				case "div":
					z = new(big.Int).Div(a, b)
				default:
					return nil
				}
			}
		}
		if z.BitLen() > 256 {
			return nil
		}
		stack = append(stack, z)
	}
	return stack[0]
}
