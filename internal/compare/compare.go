// Package compare checks ordered observations against an explicit sample plan.
package compare

import "fmt"

// Evaluator is the policy boundary shared by the original demo and SCON.
type Evaluator interface {
	Evaluate(int64) (int64, error)
}

const (
	Inconclusive = "INCONCLUSIVE"
	Mismatch     = "MISMATCH"
	SampledPass  = "SAMPLED_PASS"
)

type Result struct{ Input, Output int64 }
type Failure struct {
	Input     int64 `json:"input"`
	Legacy    int64 `json:"legacy"`
	Candidate int64 `json:"candidate"`
	Expected  int64 `json:"expected"`
}
type Report struct {
	Status              string    `json:"status"`
	Inputs              []int64   `json:"inputs"`
	Checked             int       `json:"checked"`
	Different           int       `json:"legacy_vs_candidate"`
	LegacyViolations    int       `json:"legacy_vs_contract"`
	CandidateViolations int       `json:"candidate_vs_contract"`
	Failures            []Failure `json:"failures"`
	Problem             string    `json:"problem,omitempty"`
}

// Sample preserves earlier failures if a later observation is missing or malformed.
func Sample(c Evaluator, inputs []int64, legacy, candidate []Result) Report {
	r := Report{Status: Inconclusive, Inputs: inputs, Failures: []Failure{}}
	if len(inputs) == 0 {
		r.Problem = "empty sample"
		return r
	}
	seen := make(map[int64]bool)
	for i, x := range inputs {
		if seen[x] {
			r.Problem = fmt.Sprintf("duplicate planned input %d", x)
			return r
		}
		seen[x] = true
		if i >= len(legacy) || i >= len(candidate) || legacy[i].Input != x || candidate[i].Input != x {
			r.Problem = fmt.Sprintf("missing or out-of-order result at position %d for input %d", i, x)
			return r
		}
		want, err := c.Evaluate(x)
		if err != nil {
			r.Problem = err.Error()
			return r
		}
		a, b := legacy[i].Output, candidate[i].Output
		r.Checked++
		if a != b {
			r.Different++
		}
		if a != want {
			r.LegacyViolations++
		}
		if b != want {
			r.CandidateViolations++
		}
		if a != want || b != want {
			r.Failures = append(r.Failures, Failure{x, a, b, want})
		}
	}
	if len(legacy) != len(inputs) || len(candidate) != len(inputs) {
		r.Problem = "unexpected extra results"
		return r
	}
	r.Status = SampledPass
	if len(r.Failures) > 0 {
		r.Status = Mismatch
	}
	return r
}
