package typed

import (
	"errors"
	"fmt"

	"github.com/scon-lang/scon/internal/sconjson"
)

const GuaranteedSpecification = "scon/draft-3"

// Property identifies a clause in an exact artifact, even if several rules
// give their properties the same name.
type Property struct {
	Rule   string `json:"rule"`
	Digest string `json:"contract_sha256"`
	Phase  string `json:"phase"`
	Name   string `json:"name"`
}

type Check struct {
	Property Property `json:"property"`
	Passed   bool     `json:"passed"`
}

// Failure records the local invocation. Observed is diagnostic only and must
// never become the result of a failed evaluation.
type Failure struct {
	Property Property `json:"property"`
	Input    any      `json:"input"`
	Observed any      `json:"observed,omitempty"`
}

type clause struct {
	id        Property
	predicate expr
}

func (c *compiler) guarantees(v any, summary Summary) ([]*clause, error) {
	groups, err := sconjson.Object(v, "requires", "ensures", "invariants")
	if err != nil {
		return nil, fmt.Errorf("guarantees: %w", err)
	}
	seen := map[string]bool{}
	var clauses []*clause
	for _, phase := range []string{"requires", "ensures", "invariants"} {
		properties, ok := groups[phase].(object)
		if !ok {
			return nil, fmt.Errorf("%s must be a named predicate map", phase)
		}
		c.phase = phase
		for _, name := range keys(properties) {
			if !identifier.MatchString(name) || seen[name] {
				return nil, fmt.Errorf("invalid or repeated property %q", name)
			}
			seen[name] = true
			check, err := c.compile(properties[name])
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", phase, name, err)
			}
			if check.result.kind != "Boolean" {
				return nil, fmt.Errorf("%s.%s must be Boolean", phase, name)
			}
			id := Property{Rule: summary.Rule, Digest: summary.Digest, Phase: phase, Name: name}
			clauses = append(clauses, &clause{id: id, predicate: check})
		}
	}
	if len(clauses) == 0 || clauses[len(clauses)-1].id.Phase == "requires" {
		return nil, errors.New("expected at least one postcondition or invariant")
	}
	return clauses, nil
}

// execution is private to one evaluation. A sweep accumulates counts instead
// of storing a trace for every input.
type execution struct {
	checks  []Check
	failure *Failure
	counts  map[*clause]*Coverage
}

func (log *execution) check(p *clause, x frame, c *Contract) bool {
	passed := p.predicate.run(x).(bool)
	if log.counts == nil {
		log.checks = append(log.checks, Check{Property: p.id, Passed: passed})
	} else {
		counter := log.counts[p]
		counter.Checked++
		if !passed {
			counter.Failed++
		}
	}
	if !passed {
		log.failure = &Failure{Property: p.id, Input: c.input.wire(x.input)}
		if x.output != nil {
			log.failure.Observed = c.output.wire(x.output)
		}
	}
	return passed
}

func (c *Contract) invoke(input any, log *execution) any {
	x := frame{input: input, log: log}
	remaining := c.clauses
	for len(remaining) > 0 && remaining[0].id.Phase == "requires" {
		if !log.check(remaining[0], x, c) {
			return nil
		}
		remaining = remaining[1:]
	}
	x.output = c.body.run(x)
	if x.output == nil {
		return nil
	}
	for _, p := range remaining {
		if !log.check(p, x, c) {
			return nil
		}
	}
	return x.output
}

func (c *Contract) excluded(f *Failure) bool {
	return f != nil && f.Property.Digest == c.summary.Digest && f.Property.Phase == "requires"
}
