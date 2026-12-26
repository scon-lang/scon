package core

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"slices"
	"strings"
)

// The local exchange profile is independent of both Core and trace versions.
// Only the caller selects files. Received data never supplies paths or commands.
const (
	catalogHeader  = "scon-catalog 0.1\n"
	evidenceHeader = "scon-evidence 0.1\n"
	exchangeDomain = "scon/exchange/0.1"
)

func (s *System) catalogEntry() string {
	return fmt.Sprintf("contract %s %s %s %s\n", s.Version, s.Name, s.SourceSHA, s.ContractIRHash())
}

// Discover validates each explicit snapshot. A catalog has no implicit latest
// revision, so distinct artifacts with the same system name are ambiguous.
func Discover(paths []string) (string, error) {
	if len(paths) == 0 {
		return "", fmt.Errorf("expected at least one native source")
	}
	entries := make(map[string]string)
	var names []string
	size := len(catalogHeader)
	for _, path := range paths {
		raw, err := readSource(path)
		if err != nil {
			return "", err
		}
		sys, err := Load(raw)
		if err != nil {
			return "", err
		}
		entry := sys.catalogEntry()
		if previous, ok := entries[sys.Name]; ok {
			if previous != entry {
				return "", fmt.Errorf("conflicting snapshots for system %s", sys.Name)
			}
			continue
		}
		size += len(entry)
		if size > MaxSourceBytes {
			return "", fmt.Errorf("UNSUPPORTED: catalog exceeds byte limit")
		}
		entries[sys.Name] = entry
		names = append(names, sys.Name)
	}
	slices.Sort(names)
	var out strings.Builder
	out.WriteString(catalogHeader)
	for _, name := range names {
		out.WriteString(entries[name])
	}
	return out.String(), nil
}

func runCatalog(cmd string, args []string, out io.Writer) error {
	if cmd == "check-catalog" {
		if len(args) < 2 {
			return fmt.Errorf("%s", NativeUsage)
		}
		catalog, err := readSource(args[0])
		if err != nil {
			return err
		}
		expected, err := Discover(args[1:])
		if err != nil {
			return err
		}
		if !bytes.Equal(catalog, []byte(expected)) {
			return fmt.Errorf("catalog differs from selected snapshots")
		}
		_, err = fmt.Fprintln(out, "catalog=Matched")
		return err
	}
	catalog, err := Discover(args)
	if err != nil {
		return err
	}
	_, err = io.WriteString(out, catalog)
	return err
}

// Regeneration checks the complete packet against locally selected artifacts.
// A matching packet can still describe a violation or an open obligation.
func (s *System) runEvidence(args []string, out io.Writer) error {
	var body strings.Builder
	body.WriteString(evidenceHeader)
	body.WriteString(s.catalogEntry())
	var verdict string
	if args[0] == "--lean" {
		plan, err := EmitLean(s)
		if err != nil {
			return err
		}
		if len(plan.LeanSource) > MaxSourceBytes {
			return fmt.Errorf("UNSUPPORTED: generated Lean artifact exceeds byte limit")
		}
		verdict = "Open"
		fmt.Fprintf(&body, "lean %s %s %s Open\n", plan.Generator, plan.Toolchain, plan.LeanSourceHash)
		for _, goal := range plan.Obligations {
			fmt.Fprintf(&body, "obligation %s\n", goal.Name)
		}
	} else {
		raw, err := readSource(args[0])
		if err != nil {
			return err
		}
		trace, err := s.ParseTrace(raw)
		if err != nil {
			return err
		}
		receipt := s.ReplayTrace(trace)
		verdict = string(receipt.Body.Verdict)
		fmt.Fprintf(&body, "replay %x %s\n%s\n", sha256.Sum256(raw), receipt.ReceiptID, receipt.Body.CanonicalBytes())
	}
	payload := body.String()
	packet := payload + "exchange_id " + DigestBytes(exchangeDomain, payload) + "\n"
	if len(packet) > MaxSourceBytes {
		return fmt.Errorf("UNSUPPORTED: evidence exceeds byte limit")
	}
	if len(args) == 2 {
		received, err := readSource(args[1])
		if err != nil {
			return err
		}
		if !bytes.Equal(received, []byte(packet)) {
			return fmt.Errorf("evidence differs from local regeneration")
		}
		packet = "evidence=Matched\nverdict=" + verdict + "\n"
	}
	if _, err := io.WriteString(out, packet); err != nil {
		return err
	}
	if verdict != string(VerdictConforms) {
		return ErrBlocked
	}
	return nil
}
