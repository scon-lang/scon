package lean4

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/scon-lang/scon/internal/stackir"
	"github.com/scon-lang/scon/internal/typed"
)

type Theorem struct {
	Name      string   `json:"theorem"`
	Phase     string   `json:"phase"`
	Property  string   `json:"property"`
	Statement string   `json:"statement"`
	Status    string   `json:"status"`
	Axioms    []string `json:"axioms,omitempty"`
}

type Report struct {
	IRHash         string           `json:"ir_sha256,omitempty"`
	Counterexample *stackir.Witness `json:"counterexample,omitempty"`
	Status         string           `json:"status"`
	Scope          string           `json:"scope"`
	Rule           string           `json:"rule"`
	Revision       string           `json:"revision"`
	Digest         string           `json:"contract_sha256"`
	Generator      string           `json:"generator"`
	Toolchain      string           `json:"toolchain"`
	LeanVersion    string           `json:"lean_version,omitempty"`
	SourceHash     string           `json:"source_sha256,omitempty"`
	CheckedHash    string           `json:"checked_source_sha256,omitempty"`
	Assumptions    []string         `json:"assumptions,omitempty"`
	Theorems       []Theorem        `json:"theorems,omitempty"`
	Reason         string           `json:"reason,omitempty"`
	Diagnostic     string           `json:"diagnostic,omitempty"`
}

// Bundle contains only regenerated data. Even replay never runs caller-provided Lean.
type Bundle struct {
	IR      []byte
	Report  Report
	Source  string
	Checked string
}

func checkerPath() (string, error) {
	home := os.Getenv("ELAN_HOME")
	if home == "" {
		if dir, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(dir, ".elan")
		}
	}
	if home != "" && filepath.IsAbs(home) {
		path := filepath.Join(home, "toolchains", "leanprover--lean4---v"+Version, "bin", "lean")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, nil
		}
	}
	path, err := exec.LookPath("lean")
	if err != nil || !filepath.IsAbs(path) {
		return "", fmt.Errorf("install %s locally or put its lean executable on PATH", Toolchain)
	}
	return path, nil
}

type checker struct{ path, dir string }

type limitedBuffer struct{ buf bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > 1<<20 {
		return 0, errors.New("Lean diagnostic limit exceeded")
	}
	return b.buf.Write(p)
}

func (ch checker) run(ctx context.Context, source string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, ch.path, args...)
	cmd.Dir = ch.dir
	cmd.Env = []string{"HOME=" + ch.dir, "LANG=C.UTF-8"}
	cmd.Stdin = strings.NewReader(source)
	var out limitedBuffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return strings.TrimSpace(out.buf.String()), err
}

type attempt struct {
	accepted   map[string][]string
	diagnostic string
	clean      bool
}

// Lean may emit a declaration using sorryAx after an earlier tactic error.
// Only accept the standard foundational axioms and require a clean process
// for the exact final set of theorems.
func axioms(s string) ([]string, bool) {
	if s == "does not depend on any axioms" {
		return []string{}, true
	}
	body, ok := strings.CutPrefix(s, "depends on axioms: [")
	if !ok || !strings.HasSuffix(body, "]") {
		return nil, false
	}
	names := strings.Split(strings.TrimSuffix(body, "]"), ", ")
	for _, name := range names {
		switch name {
		case "propext", "Quot.sound", "Classical.choice":
		default:
			return nil, false
		}
	}
	return names, true
}

func (ch checker) check(ctx context.Context, src string) (attempt, error) {
	result := attempt{accepted: map[string][]string{}}
	stdout, err := ch.run(ctx, src, "--stdin", "--json", "-j1", "-DwarningAsError=true", "-DmaxHeartbeats=400000")
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return result, fmt.Errorf("Lean process: %w", err)
	}
	for _, line := range strings.Split(stdout, "\n") {
		var msg struct{ Severity, Data string }
		if json.Unmarshal([]byte(line), &msg) != nil {
			return result, errors.New("invalid or missing Lean diagnostics")
		}
		switch msg.Severity {
		case "error", "warning":
			if result.diagnostic == "" {
				result.diagnostic = msg.Data
			}
		case "information":
			text, ok := strings.CutPrefix(msg.Data, "'SCON.")
			name, detail, found := strings.Cut(text, "' ")
			if !ok || !found {
				return result, errors.New("unexpected Lean message")
			}
			if _, exists := result.accepted[name]; exists {
				return result, errors.New("duplicate Lean theorem message")
			}
			if deps, allowed := axioms(detail); allowed {
				result.accepted[name] = deps
			}
		default:
			return result, errors.New("unknown Lean message severity")
		}
	}
	if err != nil && result.diagnostic == "" {
		return result, errors.New("Lean failed without a diagnostic")
	}
	result.clean = err == nil && result.diagnostic == ""
	return result, nil
}

// Prove checks all obligations. If some tactics fail, regenerate a smaller
// source and check that independently before crediting any surviving theorem.
func Prove(ctx context.Context, c *typed.Contract) Bundle {
	return prove(ctx, c, checkerPath)
}

func prove(ctx context.Context, c *typed.Contract, find func() (string, error)) Bundle {
	if c == nil {
		return Bundle{Report: Report{Status: "UNSUPPORTED", Reason: "missing typed contract"}}
	}
	s := c.Summary()
	b := Bundle{Report: Report{Status: "INCONCLUSIVE", Scope: "generated_lean_model", Rule: s.Rule, Revision: s.Revision, Digest: s.Digest, Generator: Generator, Toolchain: Toolchain}}
	r := &b.Report
	p, err := lower(c)
	if err != nil {
		r.Status = "UNSUPPORTED"
		r.Reason = err.Error()
		return b
	}
	b.Source = p.source(p.goals)
	r.SourceHash = digest(b.Source)
	r.Assumptions = p.assumptions
	for _, g := range p.goals {
		r.Theorems = append(r.Theorems, Theorem{Name: "SCON." + g.name, Phase: g.phase, Property: g.property, Statement: g.statement, Status: "UNPROVED"})
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	ch, err := openChecker(ctx, find, r)
	if err != nil {
		r.Reason = err.Error()
		return b
	}
	defer os.RemoveAll(ch.dir)
	checked, err := ch.check(ctx, b.Source)
	if err != nil {
		r.Reason = err.Error()
		return b
	}
	r.Diagnostic = checked.diagnostic
	candidate := b.Source
	goals := p.goals
	if _, ok := checked.accepted["domain_witness"]; !ok {
		r.Reason = "admissible input witness was not certified"
		return b
	}
	if !checked.clean {
		goals = nil
		for _, g := range p.goals {
			if _, ok := checked.accepted[g.name]; ok {
				goals = append(goals, g)
			}
		}
		if len(goals) == len(p.goals) {
			r.Reason = "Lean emitted unexpected errors"
			return b
		}
		candidate = p.source(goals)
		checked, err = ch.check(ctx, candidate)
		if err != nil {
			r.Reason = err.Error()
			return b
		}
	}
	if !checked.clean || len(checked.accepted) != len(goals) {
		r.Reason = "missing clean Lean check or unexpected axiom report"
		return b
	}
	for _, g := range goals {
		if _, ok := checked.accepted[g.name]; !ok {
			r.Reason = "missing axiom report for " + g.name
			return b
		}
	}
	b.Checked = candidate
	r.CheckedHash = digest(candidate)
	r.Status = "ALL_CHECKED"
	for i, g := range p.goals {
		if deps, ok := checked.accepted[g.name]; ok {
			r.Theorems[i].Status = "PROVED"
			r.Theorems[i].Axioms = deps
		} else {
			r.Status = "UNPROVED"
		}
	}
	return b
}

func openChecker(ctx context.Context, find func() (string, error), r *Report) (checker, error) {
	path, err := find()
	if err != nil {
		return checker{}, err
	}
	dir, err := os.MkdirTemp("", "scon-lean-*")
	if err != nil {
		return checker{}, err
	}
	ch := checker{path, dir}
	version, err := ch.run(ctx, "", "--version")
	if err != nil {
		os.RemoveAll(dir)
		return checker{}, fmt.Errorf("Lean version check: %w", err)
	}
	r.LeanVersion = version
	if !strings.HasPrefix(version, "Lean (version "+Version+",") {
		os.RemoveAll(dir)
		return checker{}, errors.New("Lean version mismatch")
	}
	return ch, nil
}
