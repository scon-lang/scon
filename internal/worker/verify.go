package worker

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/scon-lang/scon/internal/emit"
	"github.com/scon-lang/scon/internal/typed"
)

type Target struct {
	Language   string `json:"language"`
	Generator  string `json:"generator"`
	SourceHash string `json:"source_sha256"`
	DriverHash string `json:"driver_sha256"`
	Runtime    string `json:"runtime,omitempty"`
	BinaryHash string `json:"worker_sha256,omitempty"`
	Matched    int64  `json:"matching_scon_decisions"`
}

type Difference struct {
	Input     string                          `json:"input_coefficient"`
	SCON      typed.ScalarDecision            `json:"scon"`
	Decisions map[string]typed.ScalarDecision `json:"implementations"`
}

type Report struct {
	Status         string      `json:"status"`
	Scope          string      `json:"scope"`
	Rule           string      `json:"rule"`
	Revision       string      `json:"revision"`
	Digest         string      `json:"contract_sha256"`
	IRHash         string      `json:"ir_sha256"`
	Targets        []Target    `json:"targets"`
	Planned        int64       `json:"planned"`
	Visited        int64       `json:"visited"`
	Unanimous      int64       `json:"implementations_agree"`
	Matched        int64       `json:"all_match_scon"`
	Accepted       int64       `json:"scon_accepted"`
	Excluded       int64       `json:"scon_excluded_by_requires"`
	Violations     int64       `json:"scon_guarantee_violations"`
	Counterexample *Difference `json:"counterexample,omitempty"`
	Reason         string      `json:"reason,omitempty"`
}

// Verify streams one row from every required process per interpreted input.
// A completed process cannot stand in for an unavailable target.
func Verify(ctx context.Context, c *typed.Contract, programs []Program) Report {
	s := c.Summary()
	r := Report{Status: "INCONCLUSIVE", Scope: "generated_implementations_vs_interpreted_scon", Rule: s.Rule, Revision: s.Revision, Digest: s.Digest}
	if len(programs) == 0 {
		r.Reason = "no targets"
		return r
	}
	r.IRHash = programs[0].Artifact.IRHash
	seen := map[string]bool{}
	for _, p := range programs {
		a := p.Artifact
		if a.IRHash != r.IRHash || a.Digest != s.Digest || seen[p.Language] || driver(p.Language) == nil {
			r.Reason = "inconsistent artifacts or target set"
			return r
		}
		seen[p.Language] = true
		r.Targets = append(r.Targets, Target{Language: p.Language, Generator: a.Generator, SourceHash: emit.Digest([]byte(a.Source)), DriverHash: emit.Digest(driver(p.Language))})
	}
	count, cases, err := c.ScalarCases()
	if err != nil {
		r.Reason = err.Error()
		return r
	}
	r.Planned = count
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "scon-verify-*")
	if err != nil {
		r.Reason = err.Error()
		return r
	}
	defer os.RemoveAll(dir)
	procs := make([]*process, len(programs))
	for i, p := range programs {
		procs[i], err = start(ctx, filepath.Join(dir, p.Language), p.Artifact.Source, &r.Targets[i])
		if err != nil {
			r.Reason = p.Language + ": " + err.Error()
			return r
		}
		defer procs[i].close()
	}
	if err := r.compare(ctx, procs, cases); err != nil {
		r.Reason = err.Error()
		if ctx.Err() != nil {
			r.Reason = ctx.Err().Error()
		}
		return r
	}
	switch {
	case r.Visited != r.Planned:
		r.Reason = "incomplete domain"
	case r.Matched != r.Visited:
		r.Status, r.Reason = "MISMATCH", "generated implementation disagrees with the interpreted rule"
	case r.Violations > 0:
		r.Status, r.Reason = "MISMATCH", "all implementations reproduce a SCON guarantee violation"
	case r.Accepted == 0:
		r.Reason = "no admissible inputs"
	default:
		r.Status = "EXHAUSTIVE_PASS"
	}
	return r
}

func (r *Report) compare(ctx context.Context, procs []*process, cases iter.Seq2[int64, typed.ScalarDecision]) error {
	got := make([]typed.ScalarDecision, len(procs))
	for x, want := range cases {
		if err := ctx.Err(); err != nil {
			return err
		}
		input := strconv.FormatInt(x, 10)
		// Commit counts only after a complete row from each target.
		for i, p := range procs {
			d, err := p.read(input)
			if err != nil {
				return fmt.Errorf("%s: %w", r.Targets[i].Language, err)
			}
			got[i] = d
		}
		agree, match := true, true
		for i, d := range got {
			if d != got[0] {
				agree = false
			}
			if d == want {
				r.Targets[i].Matched++
			} else {
				match = false
			}
		}
		if agree {
			r.Unanimous++
		}
		if match {
			r.Matched++
		}
		r.Visited++
		switch want.Status {
		case "OK":
			r.Accepted++
		case "PRECONDITION_FAILED":
			r.Excluded++
		case "GUARANTEE_VIOLATION":
			r.Violations++
		default:
			return errors.New("unexpected SCON status")
		}
		// Prefer a translation discrepancy to a shared policy violation.
		if (!match && r.Visited-r.Matched == 1) || (want.Status == "GUARANTEE_VIOLATION" && r.Counterexample == nil) {
			observed := make(map[string]typed.ScalarDecision, len(got))
			for i, d := range got {
				observed[r.Targets[i].Language] = d
			}
			r.Counterexample = &Difference{input, want, observed}
		}
	}
	for i, p := range procs {
		if err := p.finish(); err != nil {
			return fmt.Errorf("%s: %w", r.Targets[i].Language, err)
		}
	}
	return ctx.Err()
}
