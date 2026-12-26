// Command scon exposes the same contract catalog to CLI and MCP clients.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/scon-lang/scon/internal/core"
	"github.com/scon-lang/scon/internal/protocol"
	"github.com/scon-lang/scon/internal/scalar"
)

const usage = `scon · System Contract Object Notation
Declare. Constrain. Verify.

SCON Protocol draft 1:
  scon validate FILE
  scon eval FILE INPUT
  scon compare FILE INPUT LEGACY CANDIDATE
  scon table FILE
  scon mcp FILE [FILE ...]
  scon migrate ROOT.bcs.json [DEP ...] --out NEW_DIR

Draft 2 and 3 previews (supply all pinned dependencies):
  scon typed check ROOT [DEP ...]
  scon typed eval ROOT INPUT.json [DEP ...]
  scon typed mcp ROOT [DEP ...]
  scon typed verify ROOT [DEP ...]  (Draft 3 only)

Code generation and Lean 4 (standalone Draft 3 numeric rules):
  scon generate ROOT --target lean4|ir
  scon generate ROOT --target go|typescript|python [--ir PROGRAM.json | --bundle DIR]
  scon verify-all ROOT [--ir PROGRAM.json | --bundle DIR] [--out NEW_DIR]
  scon verify-all ROOT --replay DIR
  scon verify-go|verify-typescript|verify-python ROOT [--ir PROGRAM.json | --bundle DIR]
  scon verify-ir ROOT [--ir PROGRAM.json] [--out NEW_DIR]
  scon verify-ir ROOT --bundle DIR
  scon prove ROOT [--out NEW_DIR]
  scon check-proof ROOT --bundle DIR

Native SCON 0.1 (zero-JSON core):
  scon native discover FILE...
  scon native check-catalog CATALOG FILE...
  scon native evidence FILE TRACE|--lean
  scon native check-evidence FILE TRACE|--lean PACKET
  scon native check|hash|verify|eval|replay FILE ...
  scon native emit-smt|verify-smt|emit-lean|prove-lean FILE

Pass --sha256 DIGEST immediately before FILE or ROOT to pin its bytes.
Use integer cents without leading zeroes. MCP uses standard input/output.`

func main() {
	err := run(os.Args[1:])
	if err == nil {
		return
	}
	if errors.Is(err, blocked) {
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}

var blocked = errors.New("decision blocked")

func snapshot(path, pin string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("ARTIFACT_ERROR: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("ARTIFACT_ERROR: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, errors.New("UNSUPPORTED: file exceeds byte limit")
	}
	if pin != "" && pin != fmt.Sprintf("%x", sha256.Sum256(data)) {
		return nil, errors.New("ARTIFACT_ERROR: digest mismatch")
	}
	return data, nil
}

func load(path, pin string) (*scalar.Contract, error) {
	data, err := snapshot(path, pin, scalar.MaxBytes)
	if err != nil {
		return nil, err
	}
	r, err := scalar.Load(data)
	if errors.Is(err, scalar.ErrUnsupported) {
		return nil, fmt.Errorf("UNSUPPORTED: %w", err)
	}
	if err != nil {
		return nil, fmt.Errorf("INVALID_CONTRACT: %w", err)
	}
	return r, nil
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		fmt.Println(usage)
		return nil
	}
	switch args[0] {
	case "native":
		err := core.RunCLI(args[1:], os.Stdout)
		if errors.Is(err, core.ErrBlocked) {
			return blocked
		}
		return err
	case "migrate":
		return runMigrate(args[1:])
	case "generate", "prove", "check-proof", "verify-ir", "verify-go", "verify-all", "verify-python", "verify-typescript":
		return runBackend(args)
	}
	if args[0] == "typed" {
		return runTyped(args[1:])
	}
	cmd, args := args[0], args[1:]
	pin := ""
	if len(args) > 0 && args[0] == "--sha256" {
		if len(args) < 3 || args[1] == "" {
			return errors.New(usage)
		}
		pin, args = args[1], args[2:]
	}
	n := map[string]int{"validate": 1, "eval": 2, "compare": 4, "table": 1, "mcp": len(args)}[cmd]
	if n == 0 || len(args) != n || cmd == "mcp" && pin != "" && n != 1 {
		return errors.New(usage)
	}
	files := args[:1]
	if cmd == "mcp" {
		files = args
	}
	var rules []*scalar.Contract
	for _, file := range files {
		r, err := load(file, pin)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		rules = append(rules, r)
	}
	catalog, err := protocol.New(rules...)
	if err != nil {
		return err
	}
	r := rules[0]
	hash := r.SHA256()
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	switch cmd {
	case "mcp":
		return server(catalog).Run(context.Background(), &mcp.StdioTransport{})
	case "table":
		return table(r, os.Stdout)
	case "validate":
		summary, err := catalog.Validate(hash)
		if err != nil {
			return err
		}
		return enc.Encode(summary)
	case "eval":
		d, err := catalog.Evaluate(hash, args[1])
		if err != nil {
			return err
		}
		if err := enc.Encode(d); err != nil {
			return err
		}
		if d.Status != "OK" {
			return blocked
		}
	case "compare":
		result, err := catalog.Compare(hash, args[1], args[2], args[3])
		if err != nil {
			return err
		}
		if err := enc.Encode(result); err != nil {
			return err
		}
		if result.Status != "SAMPLED_PASS" {
			return blocked
		}
	}
	return nil
}

func table(r *scalar.Contract, dst io.Writer) error {
	w := bufio.NewWriter(dst)
	lo, hi := r.Domain()
	for x := lo; ; x++ {
		y, err := r.Evaluate(x)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "%d,%d\n", x, y); err != nil {
			return err
		}
		if x == hi {
			break
		}
	}
	return w.Flush()
}
