package multilang

import (
	"context"
	"fmt"

	"github.com/scon-lang/scon/internal/stackir"
	"github.com/scon-lang/scon/internal/typed"
	"github.com/scon-lang/scon/internal/worker"
)

type Report = worker.Report

type Bundle struct {
	IR      []byte
	Sources map[string]string
	Report  Report
}

// Verify generates each requested artifact locally. No target selection
// means all three implementations. Clients cannot provide executable paths.
func Verify(ctx context.Context, c *typed.Contract, ir []byte, targets ...string) (Report, error) {
	b, err := Run(ctx, c, ir, targets...)
	return b.Report, err
}

// Run retains the exact source files sent to the drivers for local evidence.
func Run(ctx context.Context, c *typed.Contract, ir []byte, targets ...string) (Bundle, error) {
	if len(targets) == 0 {
		targets = []string{Go, TypeScript, Python}
	}
	if ir == nil {
		var err error
		ir, err = stackir.Compile(c)
		if err != nil {
			return Bundle{}, fmt.Errorf("UNSUPPORTED: %w", err)
		}
	}
	b := Bundle{IR: ir, Sources: make(map[string]string, len(targets))}
	var programs []worker.Program
	for _, target := range targets {
		if _, exists := b.Sources[target]; exists {
			return Bundle{}, fmt.Errorf("duplicate target %q", target)
		}
		artifact, err := Generate(c, ir, target)
		if err != nil {
			return Bundle{}, err
		}
		b.Sources[target] = artifact.Source
		programs = append(programs, worker.Program{Language: target, Artifact: artifact})
	}
	b.Report = worker.Verify(ctx, c, programs)
	return b, nil
}
