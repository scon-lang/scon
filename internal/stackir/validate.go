package stackir

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/scon-lang/scon/internal/sconjson"
	"github.com/scon-lang/scon/internal/typed"
)

var checkID = regexp.MustCompile(`^(requires|ensures|invariants)\.[a-z][a-z0-9_]*$`)

// Validate checks the byte format, pin and stack discipline only. Translation
// equivalence is checked independently by Lean, never by regenerating in Go.
func Validate(c *typed.Contract, data []byte) error {
	if len(data) > MaxBytes {
		return errors.New("IR exceeds byte limit")
	}
	r, err := read(c)
	if err != nil {
		return err
	}
	raw, err := sconjson.Decode(data, true)
	if err != nil {
		return err
	}
	m, err := sconjson.Object(raw, "format", "contract_sha256", "input", "output", "body", "checks")
	if err != nil {
		return err
	}
	for _, name := range []string{"input", "output"} {
		fields := []string{"type", "min", "max"}
		p := r.Input
		if name == "output" {
			p = r.Output
		}
		if p.Kind != "Integer" {
			fields = append(fields, "scale")
		}
		if p.Kind == "Money" {
			fields = append(fields, "currency")
		}
		if _, err := sconjson.Object(m[name], fields...); err != nil {
			return err
		}
	}
	checks, ok := m["checks"].([]any)
	if !ok || len(checks) == 0 {
		return errors.New("IR requires checks")
	}
	for _, v := range checks {
		if _, err := sconjson.Object(v, "id", "code"); err != nil {
			return err
		}
	}
	var img Program
	if err := json.Unmarshal(data, &img); err != nil {
		return err
	}
	if img.Format != Format || img.Digest != c.Summary().Digest {
		return errors.New("IR format or contract digest mismatch")
	}
	if img.Input != r.Input || img.Output != r.Output {
		return errors.New("IR port mismatch")
	}
	if err := validateCode(img.Body, false, false); err != nil {
		return fmt.Errorf("body: %w", err)
	}
	seen := map[string]bool{}
	for _, p := range img.Checks {
		if seen[p.ID] || !checkID.MatchString(p.ID) {
			return errors.New("duplicate or malformed check id")
		}
		seen[p.ID] = true
		if err := validateCode(p.Code, true, !strings.HasPrefix(p.ID, "requires.")); err != nil {
			return fmt.Errorf("%s: %w", p.ID, err)
		}
	}
	return nil
}

// n = exact integer, b = boolean. The top of stack is the last element.
func validateCode(code []string, flag, allowOutput bool) error {
	stack := []byte{}
	for i, op := range code {
		n := len(stack)
		var need string
		var give byte
		switch op {
		case "input":
			give = 'n'
		case "output":
			if !allowOutput {
				return errors.New("output is not available here")
			}
			give = 'n'
		case "true", "false":
			give = 'b'
		case "dup":
			if n == 0 {
				return errors.New("dup on empty stack")
			}
			give = stack[n-1]
		case "add", "sub", "mul", "div":
			if op == "div" && (i == 0 || !strings.HasPrefix(code[i-1], "push:") || code[i-1] == "push:0") {
				return errors.New("expected positive literal divisor")
			}
			need, give = "nn", 'n'
		case "ge", "eq_num":
			need, give = "nn", 'b'
		case "eq_bool", "and":
			need, give = "bb", 'b'
		case "not":
			need, give = "b", 'b'
		case "select":
			if n < 3 || stack[n-3] != 'b' || stack[n-2] != stack[n-1] {
				return errors.New("invalid select operands")
			}
			stack = append(stack[:n-3], stack[n-1])
			continue
		default:
			s, ok := strings.CutPrefix(op, "push:")
			v, err := strconv.ParseUint(s, 10, 63)
			if !ok || err != nil || strconv.FormatUint(v, 10) != s {
				return fmt.Errorf("invalid opcode %q", op)
			}
			give = 'n'
		}
		if n < len(need) || string(stack[n-len(need):]) != need {
			return fmt.Errorf("wrong stack at instruction %d (%s)", i, op)
		}
		stack = append(stack[:n-len(need)], give)
	}
	if len(stack) != 1 || (stack[0] == 'b') != flag {
		return errors.New("wrong result type or stack height")
	}
	return nil
}
