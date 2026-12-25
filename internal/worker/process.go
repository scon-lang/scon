// Package worker runs fixed local drivers against generated source only.
package worker

import (
	"bufio"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/scon-lang/scon/internal/emit"
	"github.com/scon-lang/scon/internal/typed"
)

//go:embed drivers/go.go.txt
var goDriver []byte

//go:embed drivers/python.py
var pyDriver []byte

//go:embed drivers/typescript.mjs
var tsDriver []byte

type Program struct {
	Language string
	Artifact emit.Artifact
}

func driver(lang string) []byte {
	switch lang {
	case "go":
		return goDriver
	case "python":
		return pyDriver
	case "typescript":
		return tsDriver
	default:
		return nil
	}
}

type process struct {
	cmd  *exec.Cmd
	rows *bufio.Scanner
}

func start(ctx context.Context, dir, source string, t *Target) (*process, error) {
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}
	env := []string{"HOME=" + dir}
	var cmd *exec.Cmd
	switch t.Language {
	case "go":
		exe := filepath.Join(dir, "compare")
		if err := buildGo(ctx, dir, exe, source, t); err != nil {
			return nil, err
		}
		cmd = exec.CommandContext(ctx, exe)
	case "python", "typescript":
		tool, rule, main := "python3", "rule.py", "driver.py"
		args := []string{"-I", "-B", "-S", main}
		if t.Language == "typescript" {
			tool, rule, main = "node", "rule.mts", "driver.mjs"
			args = []string{"--experimental-strip-types", main}
		}
		path, err := exec.LookPath(tool)
		if err != nil || !filepath.IsAbs(path) {
			return nil, fmt.Errorf("missing local runtime %s", tool)
		}
		version := exec.CommandContext(ctx, path, "--version")
		version.Dir, version.Env = dir, env
		info, err := version.Output()
		if err != nil {
			return nil, fmt.Errorf("%s version: %w", tool, err)
		}
		t.Runtime = strings.TrimSpace(string(info))
		if t.Language == "typescript" {
			t.Runtime = "Node.js " + t.Runtime
		}
		if err := os.WriteFile(filepath.Join(dir, rule), []byte(source), 0600); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(dir, main), driver(t.Language), 0600); err != nil {
			return nil, err
		}
		cmd = exec.CommandContext(ctx, path, args...)
	default:
		return nil, errors.New("unknown target")
	}
	cmd.Dir, cmd.Env = dir, env
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &process{cmd: cmd, rows: scanner(stdout)}, nil
}

func scanner(rows io.Reader) *bufio.Scanner {
	s := bufio.NewScanner(rows)
	s.Buffer(make([]byte, 4096), 2*typed.MaxBytes)
	return s
}

func (p *process) close() {
	if p.cmd != nil && p.cmd.ProcessState == nil {
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
	}
}

func (p *process) finish() error {
	if p.rows.Scan() {
		return errors.New("extra decisions")
	}
	if err := p.rows.Err(); err != nil {
		return err
	}
	if p.cmd != nil {
		return p.cmd.Wait()
	}
	return nil
}

func (p *process) read(x string) (typed.ScalarDecision, error) {
	var d typed.ScalarDecision
	if !p.rows.Scan() {
		if err := p.rows.Err(); err != nil {
			return d, err
		}
		return d, fmt.Errorf("missing decision for %s", x)
	}
	fields := strings.Split(p.rows.Text(), "\t")
	if len(fields) != 4 || fields[0] != x || fields[1] == "" {
		return d, fmt.Errorf("invalid or out-of-order decision at %s", x)
	}
	d.Status, d.Output, d.FailedCheck = fields[1], fields[2], fields[3]
	if d.Output != "" {
		n, err := strconv.ParseInt(d.Output, 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != d.Output {
			return d, fmt.Errorf("invalid output at %s", x)
		}
	}
	return d, nil
}
