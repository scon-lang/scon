package typed

import (
	"context"
	"errors"
	"fmt"
)

const maxInputs int64 = 1_000_001
const maxWork int64 = 64_000_000

type Coverage struct {
	Property Property `json:"property"`
	Checked  int64    `json:"checked"`
	Failed   int64    `json:"failed"`
}
type Counterexample struct {
	RootInput any     `json:"root_input"`
	Failure   Failure `json:"failure"`
}
type Report struct {
	Digest         string          `json:"contract_sha256"`
	Scope          string          `json:"scope"`
	Status         string          `json:"status"`
	Reason         string          `json:"reason,omitempty"`
	Planned        int64           `json:"planned,omitempty"`
	Visited        int64           `json:"visited"`
	Excluded       int64           `json:"excluded_by_requires"`
	Completed      int64           `json:"completed"`
	Coverage       []Coverage      `json:"coverage"`
	Counterexample *Counterexample `json:"counterexample,omitempty"`
}

// A domain maps each index to one value. Check products before multiplying
// and spans before adding one, including intervals ending at MaxInt64.
type domain struct {
	size int64
	at   func(int64) any
}

func (t typ) domain() (domain, error) {
	tooLarge := errors.New("domain exceeds 1,000,001 inputs")
	switch t.kind {
	case "DateTime":
		return domain{}, errors.New("DateTime has no bounded enumeration in this profile")
	case "Boolean":
		return domain{2, func(i int64) any { return i != 0 }}, nil
	case "Enum":
		return domain{int64(len(t.members)), func(i int64) any { return t.members[i] }}, nil
	case "Record":
		names := keys(t.fields)
		fields := make([]domain, len(names))
		size := int64(1)
		for i, k := range names {
			field, err := t.fields[k].domain()
			if err != nil {
				return domain{}, fmt.Errorf("%s: %w", k, err)
			}
			if size > maxInputs/field.size {
				return domain{}, tooLarge
			}
			size *= field.size
			fields[i] = field
		}
		return domain{size, func(i int64) any {
			value := object{}
			for k := len(names) - 1; k >= 0; k-- {
				field := fields[k]
				value[names[k]] = field.at(i % field.size)
				i /= field.size
			}
			return value
		}}, nil
	default:
		if t.hi-t.lo >= maxInputs {
			return domain{}, tooLarge
		}
		return domain{t.hi - t.lo + 1, func(i int64) any { return t.lo + i }}, nil
	}
}

// Verify checks the interpreted graph for each root input. Exclusions apply
// only to root requirements. A caller must satisfy every invoked dependency.
func (c *Contract) Verify(ctx context.Context) Report {
	report := Report{Digest: c.summary.Digest, Scope: "interpreted_root_domain", Status: "INCONCLUSIVE", Coverage: make([]Coverage, len(c.graphClauses))}
	if len(c.clauses) == 0 {
		report.Reason = "verification requires SCON draft 3"
		return report
	}
	log := &execution{counts: map[*clause]*Coverage{}}
	for i, p := range c.graphClauses {
		report.Coverage[i].Property = p.id
		log.counts[p] = &report.Coverage[i]
	}
	plan, err := c.input.domain()
	if err != nil {
		report.Reason = err.Error()
		return report
	}
	report.Planned = plan.size
	if plan.size > maxWork/int64(c.cost) {
		report.Reason = "expanded expression budget exceeded"
		return report
	}
	for i := int64(0); i < plan.size; i++ {
		if err := ctx.Err(); err != nil {
			report.Reason = err.Error()
			return report
		}
		x := plan.at(i)
		log.failure = nil
		c.invoke(x, log)
		report.Visited++
		switch {
		case c.excluded(log.failure):
			report.Excluded++
		case log.failure != nil:
			report.Status = "MISMATCH"
			report.Counterexample = &Counterexample{RootInput: c.input.wire(x), Failure: *log.failure}
			return report
		default:
			report.Completed++
		}
	}
	if report.Completed == 0 {
		report.Reason = "no admissible root inputs"
		return report
	}
	report.Status = "EXHAUSTIVE_PASS"
	return report
}
