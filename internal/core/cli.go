package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"strings"
)

// MaxSourceBytes caps single-file native source reads to prevent runaway I/O.
const MaxSourceBytes = 4 << 20 // 4 MiB

// ParseValue parses a plain-text CLI value matching a declared domain without JSON.
// Formats: Bool -> true|false, Int -> canonical signed decimal, Enum -> Enum.Case
// or Case, Record -> field1=val1,field2=val2 (or Type{field1=val1,field2=val2}).
func (s *System) ParseValue(dom Domain, text string) (Value, error) {
	text = strings.TrimSpace(text)
	switch dom.Kind {
	case "unit":
		if text == "()" || text == "Unit" || text == "" {
			return UnitValue(), nil
		}
		return Value{}, fmt.Errorf("expected Unit value, got %q", text)
	case "boolean":
		if text == "true" {
			return BoolValue(true), nil
		}
		if text == "false" {
			return BoolValue(false), nil
		}
		return Value{}, fmt.Errorf("expected Bool (true or false), got %q", text)
	case "interval":
		if !isCanonicalDecimal(text) {
			return Value{}, fmt.Errorf("expected canonical integer, got %q", text)
		}
		v, ok := new(big.Int).SetString(text, 10)
		if !ok {
			return Value{}, fmt.Errorf("invalid integer %q", text)
		}
		return BigIntValue(v), nil
	case "named":
		if cases, isEnum := s.enums[dom.Name]; isEnum {
			caseName := text
			if prefix := dom.Name + "."; strings.HasPrefix(text, prefix) {
				caseName = strings.TrimPrefix(text, prefix)
			}
			if !cases[caseName] {
				return Value{}, fmt.Errorf("unknown case %q for enum %s", text, dom.Name)
			}
			return EnumValue(dom.Name, caseName), nil
		}
		if rec, isRec := s.records[dom.Name]; isRec {
			body := text
			if strings.HasPrefix(body, dom.Name+"{") && strings.HasSuffix(body, "}") {
				body = strings.TrimSuffix(strings.TrimPrefix(body, dom.Name+"{"), "}")
			} else if strings.HasPrefix(body, "{") && strings.HasSuffix(body, "}") {
				body = strings.TrimSuffix(strings.TrimPrefix(body, "{"), "}")
			}
			parts := strings.Split(body, ",")
			fdom := make(map[string]Domain, len(rec.Fields))
			for _, f := range rec.Fields {
				fdom[f.Name] = f.Domain
			}
			fields := make(map[string]Value, len(rec.Fields))
			for _, part := range parts {
				part = strings.TrimSpace(part)
				if part == "" {
					return Value{}, fmt.Errorf("empty field in record %s", dom.Name)
				}
				k, vStr, ok := strings.Cut(part, "=")
				if !ok {
					return Value{}, fmt.Errorf("expected field=value in record %s, got %q", dom.Name, part)
				}
				k = strings.TrimSpace(k)
				fd, exists := fdom[k]
				if !exists {
					return Value{}, fmt.Errorf("unknown field %q for record %s", k, dom.Name)
				}
				if _, dup := fields[k]; dup {
					return Value{}, fmt.Errorf("duplicate field %q for record %s", k, dom.Name)
				}
				val, err := s.ParseValue(fd, vStr)
				if err != nil {
					return Value{}, fmt.Errorf("record %s.%s: %w", dom.Name, k, err)
				}
				fields[k] = val
			}
			if len(fields) != len(rec.Fields) {
				return Value{}, fmt.Errorf("incomplete record %s", dom.Name)
			}
			return RecordValue(dom.Name, fields), nil
		}
		return Value{}, fmt.Errorf("unknown named domain %q", dom.Name)
	default:
		return Value{}, fmt.Errorf("unsupported domain %q", dom.Kind)
	}
}

func isCanonicalDecimal(s string) bool {
	if s == "" {
		return false
	}
	if s == "0" {
		return true
	}
	i := 0
	if s[0] == '-' {
		i = 1
		if len(s) == 1 || s[1] == '0' {
			return false
		}
	} else if s[0] == '0' {
		return false
	}
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ErrBlocked signals a valid command that produced a failing or non-exhaustive
// verification/evaluation outcome (exit code 1).
var ErrBlocked = errors.New("contract check blocked")

const NativeUsage = `SCON 0.1 native frontend (zero-JSON):
  discover FILE...                       List explicitly selected native snapshots
  check-catalog CATALOG FILE...          Compare a catalog against selected snapshots
  evidence FILE TRACE|--lean             Export a replay receipt or open obligations
  check-evidence FILE TRACE|--lean PACKET  Regenerate and compare the entire packet
  check FILE                             Parse, type-check and verify initial state
  hash FILE                              Print source_sha256, contract_ir_hash and canonical IR
  verify FILE                            Run finite reachable safety verification
  eval FILE FEATURE [KEY=VAL ...]        Evaluate one step from initial state (use --state K=V)
  replay FILE TRACE                      Replay plain-text trace and emit conformance receipt
  emit-smt FILE                          Emit QF_LIA SMT-LIB2 inductive obligations
  verify-smt FILE                        Run local z3 solver on QF_LIA obligations
  emit-lean FILE                         Emit Lean 4.19.0 model and named theorem obligations
  prove-lean FILE                        Check generated Lean 4.19.0 obligations with pinned lean`

// RunCLI executes the zero-JSON native SCON 0.1 command set.
func RunCLI(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(stdout, NativeUsage)
		return nil
	}
	cmd := args[0]
	rest := args[1:]
	if len(rest) < 1 {
		return errors.New(NativeUsage)
	}
	if cmd == "discover" || cmd == "check-catalog" {
		return runCatalog(cmd, rest, stdout)
	}
	file := rest[0]
	raw, err := readSource(file)
	if err != nil {
		return err
	}
	sys, err := Load(raw)
	if err != nil {
		return err
	}

	switch cmd {
	case "evidence", "check-evidence":
		if (cmd == "evidence" && len(rest) != 2) || (cmd == "check-evidence" && len(rest) != 3) {
			return errors.New(NativeUsage)
		}
		return sys.runEvidence(rest[1:], stdout)
	case "check":
		if len(rest) != 1 {
			return errors.New(NativeUsage)
		}
		initRes := sys.Init()
		fmt.Fprintf(stdout, "status=VALID\nversion=%s\nsystem=%s\nsource_sha256=%s\ncontract_ir_hash=%s\n",
			sys.Version, sys.Name, sys.SourceSHA, sys.ContractIRHash())
		if !initRes.OK {
			fmt.Fprintf(stdout, "init=VIOLATES:%s.%s\n", initRes.Phase, initRes.Target)
			return ErrBlocked
		}
		fmt.Fprintf(stdout, "init=OK\n")
		return nil

	case "hash":
		if len(rest) != 1 {
			return errors.New(NativeUsage)
		}
		fmt.Fprintf(stdout, "source_sha256=%s\ncontract_ir_hash=%s\ncanonical_ir=%s\n",
			sys.SourceSHA, sys.ContractIRHash(), sys.CanonicalBytes())
		return nil

	case "verify":
		if len(rest) != 1 {
			return errors.New(NativeUsage)
		}
		rep := sys.Verify(DefaultVerifyLimits)
		fmt.Fprintf(stdout, "status=%s\nsystem=%s\ncontract_ir_hash=%s\nreachable_states=%d\nrequests_visited=%d\nadmitted=%d\nexcluded=%d\n",
			rep.Status, sys.Name, sys.ContractIRHash(),
			rep.ReachableStates, rep.RequestsVisited, rep.Admitted, rep.Excluded)
		if rep.Reason != "" {
			fmt.Fprintf(stdout, "reason=%s\n", rep.Reason)
		}
		if rep.FailurePhase != "" {
			fmt.Fprintf(stdout, "failure=%s.%s\n", rep.FailurePhase, rep.FailureTarget)
		}
		if rep.Status != VerifyExhaustive {
			return ErrBlocked
		}
		return nil

	case "eval":
		if len(rest) < 2 {
			return errors.New(NativeUsage)
		}
		featureName := rest[1]
		feat, ok := sys.featureMap[featureName]
		if !ok {
			return fmt.Errorf("unknown feature %q in system %s", featureName, sys.Name)
		}
		initRes := sys.Init()
		if !initRes.OK {
			return fmt.Errorf("initial state violation: %s.%s", initRes.Phase, initRes.Target)
		}
		pre := initRes.State.Clone()
		inDom := make(map[string]Domain, len(feat.Inputs))
		for _, in := range feat.Inputs {
			inDom[in.Name] = in.Domain
		}
		seenState := make(map[string]bool)
		inputs := make(map[string]Value, len(feat.Inputs))
		for i := 2; i < len(rest); i++ {
			arg := rest[i]
			if arg == "--state" {
				if i+1 >= len(rest) {
					return errors.New("--state requires field=value")
				}
				i++
				k, vStr, ok := strings.Cut(rest[i], "=")
				if !ok {
					return fmt.Errorf("expected field=value after --state, got %q", rest[i])
				}
				stDecl, exists := sys.stateMap[k]
				if !exists {
					return fmt.Errorf("unknown state field %q", k)
				}
				v, err := sys.ParseValue(stDecl.Domain, vStr)
				if err != nil {
					return fmt.Errorf("state %s: %w", k, err)
				}
				if seenState[k] {
					return fmt.Errorf("duplicate state field %q", k)
				}
				seenState[k] = true
				pre[k] = v
				continue
			}
			k, vStr, ok := strings.Cut(arg, "=")
			if !ok {
				return fmt.Errorf("expected param=value, got %q", arg)
			}
			dom, exists := inDom[k]
			if !exists {
				return fmt.Errorf("unknown input parameter %q for feature %s", k, featureName)
			}
			v, err := sys.ParseValue(dom, vStr)
			if err != nil {
				return fmt.Errorf("input %s: %w", k, err)
			}
			if _, dup := inputs[k]; dup {
				return fmt.Errorf("duplicate parameter %q", k)
			}
			inputs[k] = v
		}
		if phase, target := sys.ValidateState(pre); phase != "" {
			return fmt.Errorf("invalid starting state: %s.%s", phase, target)
		}
		out := sys.Step(featureName, pre, inputs)
		fmt.Fprintf(stdout, "status=%s\nfeature=%s\n", out.Status, featureName)
		if out.Status == StatusOK {
			fmt.Fprintf(stdout, "result=%s\npost=%s\n", out.Result.String(), sys.StateKey(out.Successor))
			return nil
		}
		if key := out.FailureKey(); key != "" {
			fmt.Fprintf(stdout, "failure=%s\n", key)
		}
		fmt.Fprintf(stdout, "post=%s\n", sys.StateKey(out.Successor))
		return ErrBlocked

	case "replay":
		if len(rest) != 2 {
			return errors.New(NativeUsage)
		}
		traceRaw, err := readSource(rest[1])
		if err != nil {
			return err
		}
		tr, err := sys.ParseTrace(traceRaw)
		if err != nil {
			return err
		}
		rcpt := sys.ReplayTrace(tr)
		exclParts := make([]string, len(rcpt.Body.ExcludedIndices))
		for i, idx := range rcpt.Body.ExcludedIndices {
			exclParts[i] = fmt.Sprintf("%d", idx)
		}
		fmt.Fprintf(stdout, "receipt_id=%s\nverdict=%s\nsystem=%s\ncontract_ir_hash=%s\nbinding_id=%s\ntrace_id=%s\nscope=Trace(%d,%d)\nconforming=%d\nexcluded_indices=[%s]\n",
			rcpt.ReceiptID, rcpt.Body.Verdict, sys.Name,
			rcpt.Body.ContractIRHash, rcpt.Body.BindingID, rcpt.Body.TraceID,
			rcpt.Body.ScopeStart, rcpt.Body.ScopeEnd,
			rcpt.Body.ConformingCount, strings.Join(exclParts, ","))
		if rcpt.Body.BreakIndex != nil {
			fmt.Fprintf(stdout, "break_index=%d\n", *rcpt.Body.BreakIndex)
		}
		if rcpt.Body.FailureKey != "" {
			fmt.Fprintf(stdout, "failure=%s\n", rcpt.Body.FailureKey)
		}
		if rcpt.Body.Reason != "" {
			fmt.Fprintf(stdout, "reason=%s\n", rcpt.Body.Reason)
		}
		fmt.Fprintf(stdout, "binding_pinned=%t\nreceipt_body=%s\n", tr.Binding.ExplicitPin, rcpt.Body.CanonicalBytes())
		if rcpt.Body.Verdict != VerdictConforms {
			return ErrBlocked
		}
		return nil

	case "emit-smt":
		if len(rest) != 1 {
			return errors.New(NativeUsage)
		}
		plan, err := EmitSMT(sys)
		if err != nil {
			return err
		}
		for i, ob := range plan.Obligations {
			if i > 0 {
				fmt.Fprintln(stdout, "(reset)")
			}
			fmt.Fprintf(stdout, "; === obligation: %s (%s) ===\n%s", ob.Name, ob.Kind, ob.Script)
		}
		return nil

	case "verify-smt":
		if len(rest) != 1 {
			return errors.New(NativeUsage)
		}
		rep := CheckSMT(context.Background(), sys, "")
		fmt.Fprintf(stdout, "status=%s\nsystem=%s\ncontract_ir_hash=%s\nlogic=%s\n",
			rep.Status, rep.SystemName, rep.ContractIRHash, rep.Logic)
		if rep.SolverVersion != "" {
			fmt.Fprintf(stdout, "solver=%s\n", rep.SolverVersion)
		}
		for _, r := range rep.Results {
			line := fmt.Sprintf("obligation.%s=%s", r.Name, r.SolverStatus)
			if r.ReplayedKey != "" {
				line += " (replayed=" + r.ReplayedKey + ")"
			}
			fmt.Fprintln(stdout, line)
			if r.Diagnostic != "" {
				fmt.Fprintf(stdout, "diagnostic.%s=%q\n", r.Name, r.Diagnostic)
			}
		}
		if rep.Reason != "" {
			fmt.Fprintf(stdout, "reason=%s\n", rep.Reason)
		}
		if rep.Status != SMTSymbolicUnsat {
			return ErrBlocked
		}
		return nil

	case "emit-lean":
		if len(rest) != 1 {
			return errors.New(NativeUsage)
		}
		plan, err := EmitLean(sys)
		if err != nil {
			return err
		}
		fmt.Fprint(stdout, plan.LeanSource)
		return nil

	case "prove-lean":
		if len(rest) != 1 {
			return errors.New(NativeUsage)
		}
		rep := CheckLean(context.Background(), sys, "")
		fmt.Fprintf(stdout, "status=%s\nsystem=%s\ncontract_ir_hash=%s\ntoolchain=%s\nlean_source_sha256=%s\n",
			rep.Status, rep.SystemName, rep.ContractIRHash, rep.Toolchain, rep.LeanSourceHash)
		if rep.LeanVersion != "" {
			fmt.Fprintf(stdout, "lean_version=%s\n", rep.LeanVersion)
		}
		for _, ob := range rep.Obligations {
			fmt.Fprintf(stdout, "theorem.%s=%s\n", ob.Name, ob.Status)
		}
		if rep.Reason != "" {
			fmt.Fprintf(stdout, "reason=%s\n", rep.Reason)
		}
		if rep.Diagnostic != "" {
			fmt.Fprintf(stdout, "diagnostic=%q\n", rep.Diagnostic)
		}
		for _, f := range sys.Features {
			if n, ok := rep.FeatureWitnesses[f.Name]; ok {
				fmt.Fprintf(stdout, "reachable_admissions.%s=%d\n", f.Name, n)
			}
		}
		if rep.Status != LeanChecked {
			return ErrBlocked
		}
		return nil

	default:
		return errors.New(NativeUsage)
	}
}

func readSource(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("ARTIFACT_ERROR: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxSourceBytes+1))
	if err != nil {
		return nil, fmt.Errorf("ARTIFACT_ERROR: %w", err)
	}
	if len(data) > MaxSourceBytes {
		return nil, errors.New("UNSUPPORTED: file exceeds byte limit")
	}
	return data, nil
}
