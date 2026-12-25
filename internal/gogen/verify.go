package gogen

import (
	"context"

	"github.com/scon-lang/scon/internal/typed"
	"github.com/scon-lang/scon/internal/worker"
)

type Difference struct {
	Input string               `json:"input_coefficient"`
	SCON  typed.ScalarDecision `json:"scon"`
	Go    typed.ScalarDecision `json:"go"`
}

type Report struct {
	Status         string      `json:"status"`
	Scope          string      `json:"scope"`
	Rule           string      `json:"rule"`
	Revision       string      `json:"revision"`
	Digest         string      `json:"contract_sha256"`
	IRHash         string      `json:"ir_sha256"`
	SourceHash     string      `json:"source_sha256"`
	Generator      string      `json:"generator"`
	DriverHash     string      `json:"driver_sha256"`
	Build          string      `json:"go_build,omitempty"`
	BinaryHash     string      `json:"worker_sha256,omitempty"`
	Planned        int64       `json:"planned"`
	Visited        int64       `json:"visited"`
	Matched        int64       `json:"matching_decisions"`
	Accepted       int64       `json:"scon_accepted"`
	Excluded       int64       `json:"scon_excluded_by_requires"`
	Violations     int64       `json:"scon_guarantee_violations"`
	Counterexample *Difference `json:"counterexample,omitempty"`
	Reason         string      `json:"reason,omitempty"`
}

// Verify builds only freshly generated code. There is no client-supplied
// source, command, import path or executable in this interface.
func Verify(ctx context.Context, c *typed.Contract, ir []byte) (Report, error) {
	artifact, err := Generate(c, ir)
	if err != nil {
		return Report{}, err
	}
	return verify(ctx, c, artifact), nil
}

// Keep the original verify-go wire format while sharing the same runner.
func verify(ctx context.Context, c *typed.Contract, artifact Artifact) Report {
	run := worker.Verify(ctx, c, []worker.Program{{Language: "go", Artifact: artifact}})
	t := run.Targets[0]
	r := Report{
		Status: run.Status, Scope: "generated_go_vs_interpreted_scon", Rule: run.Rule, Revision: run.Revision,
		Digest: run.Digest, IRHash: run.IRHash, SourceHash: t.SourceHash, Generator: t.Generator,
		DriverHash: t.DriverHash, Build: t.Runtime, BinaryHash: t.BinaryHash, Planned: run.Planned,
		Visited: run.Visited, Matched: run.Matched, Accepted: run.Accepted, Excluded: run.Excluded,
		Violations: run.Violations, Reason: run.Reason,
	}
	if w := run.Counterexample; w != nil {
		r.Counterexample = &Difference{w.Input, w.SCON, w.Decisions["go"]}
	}
	if r.Status == "MISMATCH" {
		r.Reason = "generated Go disagrees with the interpreted rule"
		if r.Visited == r.Matched {
			r.Reason = "both implementations reproduce a SCON guarantee violation"
		}
	}
	return r
}
