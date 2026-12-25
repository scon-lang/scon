package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/scon-lang/scon/internal/gogen"
	"github.com/scon-lang/scon/internal/lean4"
	"github.com/scon-lang/scon/internal/multilang"
	"github.com/scon-lang/scon/internal/stackir"
	"github.com/scon-lang/scon/internal/typed"
)

func runBackend(args []string) error {
	action := args[0]
	options := map[string][]string{
		"generate":    {"--target", "--ir", "--bundle"},
		"prove":       {"--out"},
		"check-proof": {"--bundle"},
		"verify-ir":   {"--ir", "--out", "--bundle"},
	}[action]
	runtimeCheck := action == "verify-all" || action == "verify-typescript" || action == "verify-python" || action == "verify-go"
	if runtimeCheck {
		options = []string{"--ir", "--bundle"}
		if action == "verify-all" {
			options = append(options, "--out", "--replay")
		}
	}
	var files []string
	flags := map[string]string{}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			files = append(files, arg)
			continue
		}
		if arg != "--sha256" && !slices.Contains(options, arg) {
			return errors.New(usage)
		}
		i++
		if i == len(args) || args[i] == "" || flags[arg] != "" {
			return errors.New(usage)
		}
		flags[arg] = args[i]
	}
	target, bundle, path := flags["--target"], flags["--bundle"], flags["--ir"]
	out, replay := flags["--out"], flags["--replay"]
	if replay != "" {
		if path != "" || bundle != "" || out != "" {
			return errors.New(usage)
		}
		path = filepath.Join(replay, "program.ir.json")
	}
	if bundle != "" && ((out != "" && action != "verify-all") || path != "") {
		return errors.New(usage)
	}
	implementation := target == multilang.Go || target == multilang.Python || target == multilang.TypeScript
	if action == "generate" && !implementation {
		if (target != "lean4" && target != "ir") || bundle != "" || path != "" {
			return errors.New(usage)
		}
	}
	if action == "check-proof" && bundle == "" {
		return errors.New(usage)
	}
	c, err := readTyped(files, flags["--sha256"])
	if err != nil {
		return err
	}
	if action == "generate" && !implementation {
		if target == "ir" {
			ir, err := stackir.Compile(c)
			if err != nil {
				return fmt.Errorf("UNSUPPORTED: %w", err)
			}
			_, err = os.Stdout.Write(ir)
			return err
		}
		source, err := lean4.Generate(c)
		if err != nil {
			return fmt.Errorf("UNSUPPORTED: %w", err)
		}
		_, err = fmt.Print(source)
		return err
	}
	var ir []byte
	if bundle != "" && action != "check-proof" {
		path = filepath.Join(bundle, "program.ir.json")
	}
	if path != "" {
		ir, err = snapshot(path, "", stackir.MaxBytes)
		if err != nil {
			return err
		}
		if len(ir) == 0 {
			return errors.New("empty IR")
		}
	}
	ctx := context.Background()
	if implementation || runtimeCheck {
		if bundle != "" {
			b := lean4.VerifyIR(ctx, c, ir)
			if _, err := proofReport(b, bundle, c.Source()); err != nil {
				return err
			}
			if b.Report.Status != "ALL_CHECKED" {
				fmt.Fprintln(os.Stderr, b.Report.Status, b.Report.Reason)
				return blocked
			}
		}
		if runtimeCheck {
			return runComparison(ctx, c, ir, action, out, replay)
		}
		artifact, err := multilang.Generate(c, ir, target)
		if err != nil {
			return err
		}
		_, err = fmt.Print(artifact.Source)
		return err
	}
	var b lean4.Bundle
	if action == "verify-ir" {
		b = lean4.VerifyIR(ctx, c, ir)
	} else {
		b = lean4.Prove(ctx, c)
	}
	data, err := proofReport(b, bundle, c.Source())
	if err != nil {
		return err
	}
	if dir := flags["--out"]; dir != "" {
		if err := saveFiles(dir, artifacts(b, data, c.Source())); err != nil {
			return err
		}
	}
	if _, err = os.Stdout.Write(data); err != nil {
		return err
	}
	if b.Report.Status != "ALL_CHECKED" {
		return blocked
	}
	return nil
}

func proofReport(b lean4.Bundle, dir, source string) ([]byte, error) {
	data, err := json.MarshalIndent(b.Report, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	if dir != "" {
		if b.Checked == "" {
			return nil, fmt.Errorf("no checked artifact: %s", b.Report.Reason)
		}
		if err := matchFiles(dir, artifacts(b, data, source)); err != nil {
			return nil, err
		}
	}
	return data, nil
}

func artifacts(b lean4.Bundle, report []byte, source string) map[string]string {
	files := map[string]string{"contract.scon": source, "report.json": string(report), "lean-toolchain": lean4.Toolchain + "\n"}
	if b.IR != nil {
		files["program.ir.json"] = string(b.IR)
	}
	if b.Source != "" {
		files["Contract.lean"] = b.Source
	}
	if b.Checked != "" && b.Checked != b.Source {
		files["Checked.lean"] = b.Checked
	}
	return files
}

func matchFiles(dir string, files map[string]string) error {
	for name, want := range files {
		got, err := snapshot(filepath.Join(dir, name), "", int64(len(want)))
		if err != nil || string(got) != want {
			return fmt.Errorf("ARTIFACT_ERROR: regenerated %s differs from bundle or is missing", name)
		}
	}
	return nil
}

func saveFiles(dir string, files map[string]string) error {
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			return err
		}
	}
	return nil
}

func runComparison(ctx context.Context, c *typed.Contract, ir []byte, action, out, replay string) error {
	if action == "verify-go" {
		report, err := gogen.Verify(ctx, c, ir)
		if err != nil {
			return err
		}
		return printExecution(report, report.Status)
	}
	var targets []string
	if action != "verify-all" {
		targets = []string{strings.TrimPrefix(action, "verify-")}
	}
	b, err := multilang.Run(ctx, c, ir, targets...)
	if err != nil {
		return err
	}
	if out != "" || replay != "" {
		data, err := json.MarshalIndent(b.Report, "", "  ")
		if err != nil {
			return err
		}
		files := map[string]string{
			"report.json": string(data) + "\n", "contract.scon": c.Source(), "program.ir.json": string(b.IR),
			"rule.go": b.Sources[multilang.Go], "rule.mts": b.Sources[multilang.TypeScript], "rule.py": b.Sources[multilang.Python],
		}
		if replay != "" {
			if err := matchFiles(replay, files); err != nil {
				return err
			}
		} else if err := saveFiles(out, files); err != nil {
			return err
		}
	}
	return printExecution(b.Report, b.Report.Status)
}

func printExecution(report any, status string) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		return err
	}
	if status != "EXHAUSTIVE_PASS" {
		return blocked
	}
	return nil
}
