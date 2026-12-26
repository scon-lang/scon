package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// TraceVersion is the version header for plain-text native trace files.
	TraceVersion = "0.1"
	// DomainTagBinding separates canonical binding identity hashes.
	DomainTagBinding = "scon/binding/0.1"
	// DomainTagTrace separates canonical trace identity hashes.
	DomainTagTrace = "scon/trace/0.1"
	// DomainTagEvidence separates canonical unsigned receipt body hashes.
	DomainTagEvidence = "scon/evidence/0.1"
)

// Binding identifies the observation boundary connecting live telemetry to a contract.
type Binding struct {
	Version        string
	Name           string
	SystemName     string
	ContractIRHash string
	// ExplicitPin distinguishes a supplied IR identity from local file selection.
	ExplicitPin bool
}

// CanonicalBytes serializes the Binding deterministically without JSON.
func (b Binding) CanonicalBytes() string {
	return fmt.Sprintf("(binding %q %q %q %q %t)", b.Version, b.Name, b.SystemName, b.ContractIRHash, b.ExplicitPin)
}

// ID returns the domain-separated SHA-256 binding identifier.
func (b Binding) ID() string {
	return DigestBytes(DomainTagBinding, b.CanonicalBytes())
}

// ObservedResponse captures the externally observed outcome of one request.
type ObservedResponse struct {
	Kind       string // "Ok", "Excluded", "Failed"
	Value      Value  // populated when Kind == "Ok"
	FailureKey string // populated when Kind == "Excluded" (e.g. "requires.funds")
}

// CanonicalBytes serializes an ObservedResponse deterministically.
func (r *ObservedResponse) CanonicalBytes() string {
	if r == nil {
		return "(missing)"
	}
	switch r.Kind {
	case "Ok":
		return "(ok " + canonicalValueBytes(r.Value) + ")"
	case "Excluded":
		return fmt.Sprintf("(excluded %q)", r.FailureKey)
	case "Failed":
		return "(failed)"
	default:
		return fmt.Sprintf("(unknown %q)", r.Kind)
	}
}

// TraceStepRecord is one observed step (index, pre, feature, inputs, response, post).
// Nil Pre, Inputs, Response, or Post indicates unavailable telemetry (Incomplete).
type TraceStepRecord struct {
	Index    int
	Pre      State
	Feature  string
	Inputs   map[string]Value
	Response *ObservedResponse
	Post     State
}

// Trace is a pinned, ordered sequence of observed steps under one Binding.
type Trace struct {
	Version string
	Binding Binding
	Steps   []TraceStepRecord
}

func canonicalValueBytes(v Value) string {
	switch v.Kind {
	case "Unit":
		return "(unit)"
	case "Bool":
		if v.Bool {
			return "(bool true)"
		}
		return "(bool false)"
	case "Int":
		return "(int " + v.Int.String() + ")"
	case "Enum":
		return "(enum_value " + v.TypeName + " " + v.CaseName + ")"
	case "Record":
		names := make([]string, 0, len(v.Fields))
		for k := range v.Fields {
			names = append(names, k)
		}
		slices.Sort(names)
		var b strings.Builder
		b.WriteString("(record ")
		b.WriteString(v.TypeName)
		for _, k := range names {
			b.WriteString(" (field ")
			b.WriteString(k)
			b.WriteByte(' ')
			b.WriteString(canonicalValueBytes(v.Fields[k]))
			b.WriteByte(')')
		}
		b.WriteByte(')')
		return b.String()
	default:
		return "(invalid)"
	}
}

func canonicalStateBytes(sys *System, st State) string {
	if st == nil {
		return "(missing)"
	}
	var b strings.Builder
	b.WriteString("(state")
	for _, decl := range sys.States {
		b.WriteString(" (field ")
		b.WriteString(decl.Name)
		b.WriteByte(' ')
		if v, ok := st[decl.Name]; ok {
			b.WriteString(canonicalValueBytes(v))
		} else {
			b.WriteString("(missing)")
		}
		b.WriteByte(')')
	}
	b.WriteByte(')')
	return b.String()
}

func canonicalInputsBytes(inputs map[string]Value) string {
	if inputs == nil {
		return "(missing)"
	}
	names := make([]string, 0, len(inputs))
	for k := range inputs {
		names = append(names, k)
	}
	slices.Sort(names)
	var b strings.Builder
	b.WriteString("(inputs")
	for _, k := range names {
		b.WriteString(" (arg ")
		b.WriteString(k)
		b.WriteByte(' ')
		b.WriteString(canonicalValueBytes(inputs[k]))
		b.WriteByte(')')
	}
	b.WriteByte(')')
	return b.String()
}

// CanonicalBytes serializes a Trace deterministically for content addressing.
func (tr *Trace) CanonicalBytes(sys *System) string {
	ver := tr.Version
	var b strings.Builder
	fmt.Fprintf(&b, "(trace %q %s (steps", ver, tr.Binding.ID())
	for _, step := range tr.Steps {
		fmt.Fprintf(&b, " (step %d %s %q %s %s %s)",
			step.Index,
			canonicalStateBytes(sys, step.Pre),
			step.Feature,
			canonicalInputsBytes(step.Inputs),
			step.Response.CanonicalBytes(),
			canonicalStateBytes(sys, step.Post),
		)
	}
	b.WriteString("))")
	return b.String()
}

// ID returns the domain-separated SHA-256 trace identifier.
func (tr *Trace) ID(sys *System) string {
	return DigestBytes(DomainTagTrace, tr.CanonicalBytes(sys))
}

// ReceiptVerdict classifies the replay judgment of a trace segment.
type ReceiptVerdict string

const (
	VerdictInvalid    ReceiptVerdict = "Invalid"
	VerdictConforms   ReceiptVerdict = "Conforms"
	VerdictViolates   ReceiptVerdict = "Violates"
	VerdictExcluded   ReceiptVerdict = "Excluded"
	VerdictIncomplete ReceiptVerdict = "Incomplete"
)

type Premise struct {
	Index int
	Owner string
	Label string
	Basis string
}

// ReceiptBody is the unsigned canonical evidence payload for trace conformance.
type ReceiptBody struct {
	Version         string
	ContractIRHash  string
	SourceSHA256    string
	BindingID       string
	TraceID         string
	ClaimID         string
	ScopeStart      int
	ScopeEnd        int
	Method          string // "Replay"
	Verdict         ReceiptVerdict
	ConformingCount int
	ExcludedIndices []int
	BreakIndex      *int
	FailureKey      string
	Reason          string
	Tool            string
	TrustBoundary   string
	StepLimit       int
	// The trace pins the observed values. These summaries retain the named
	// premise, its owner and its basis for each evaluated admission.
	Premises []Premise
	Support  string
}

// CanonicalBytes serializes the unsigned ReceiptBody deterministically without JSON.
func (rb ReceiptBody) CanonicalBytes() string {
	var excl strings.Builder
	excl.WriteString("(excluded")
	for _, idx := range rb.ExcludedIndices {
		fmt.Fprintf(&excl, " %d", idx)
	}
	excl.WriteByte(')')

	breakStr := "(none)"
	if rb.BreakIndex != nil {
		breakStr = fmt.Sprintf("(some %d)", *rb.BreakIndex)
	}
	var premises strings.Builder
	for _, p := range rb.Premises {
		fmt.Fprintf(&premises, " (premise %d %q %q %q)", p.Index, p.Owner, p.Label, p.Basis)
	}
	return fmt.Sprintf(
		"(receipt_body %q %q %q %q %q %q (trace_scope %d %d) %q %q %d %s %s (failure %q) (reason %q) (tool %q) (trust %q) (step_limit %d) (premises%s) (support %q))",
		rb.Version, rb.ContractIRHash, rb.SourceSHA256, rb.BindingID, rb.TraceID, rb.ClaimID,
		rb.ScopeStart, rb.ScopeEnd, rb.Method, rb.Verdict, rb.ConformingCount,
		excl.String(), breakStr, rb.FailureKey, rb.Reason, rb.Tool, rb.TrustBoundary, rb.StepLimit, premises.String(), rb.Support,
	)
}

// Receipt pairs a canonical unsigned ReceiptBody with its recomputable ReceiptID.
type Receipt struct {
	ReceiptID string
	Body      ReceiptBody
}

// VerifyID checks only digest consistency. It does not authenticate capture.
// It recomputes the ReceiptID from the canonical unsigned ReceiptBody.
func (r Receipt) VerifyID() bool {
	return r.ReceiptID == DigestBytes(DomainTagEvidence, r.Body.CanonicalBytes())
}

func statesEqual(sys *System, a, b State) bool {
	if len(a) != len(sys.States) || len(b) != len(sys.States) {
		return false
	}
	for _, st := range sys.States {
		va, okA := a[st.Name]
		vb, okB := b[st.Name]
		if !okA || !okB || !va.Equal(vb) {
			return false
		}
	}
	return true
}

// ReplayTrace judges an ordered trace against a System according to the
// offline trace protocol in EVIDENCE_AND_RECEIPTS.md and returns a content-
// addressed Conformance Receipt.
func (s *System) ReplayTrace(tr *Trace) Receipt {
	irHash := s.ContractIRHash()
	if tr == nil {
		tr = &Trace{}
	}
	binding := tr.Binding
	var premises []Premise
	makeReceipt := func(verdict ReceiptVerdict, conforming int, excluded []int, breakIdx *int, failKey, reason string) Receipt {
		end := len(tr.Steps)
		if breakIdx != nil {
			end = *breakIdx
		}
		support := "Diagnostic"
		switch verdict {
		case VerdictConforms:
			support = "Observation"
		case VerdictExcluded:
			support = "Exclusion"
		case VerdictViolates:
			support = "Counterexample"
		}
		body := ReceiptBody{
			Tool:            "scon-native/replay/0.1",
			TrustBoundary:   "caller-supplied capture, projection and ordering; conditional on observed pre-state",
			StepLimit:       len(tr.Steps),
			Premises:        premises,
			Support:         support,
			Version:         TraceVersion,
			ContractIRHash:  irHash,
			SourceSHA256:    s.SourceSHA,
			BindingID:       binding.ID(),
			TraceID:         tr.ID(s),
			ClaimID:         "trace-conformance/" + s.Name,
			ScopeStart:      0,
			ScopeEnd:        end,
			Method:          "Replay",
			Verdict:         verdict,
			ConformingCount: conforming,
			ExcludedIndices: excluded,
			BreakIndex:      breakIdx,
			FailureKey:      failKey,
			Reason:          reason,
		}
		return Receipt{
			ReceiptID: DigestBytes(DomainTagEvidence, body.CanonicalBytes()),
			Body:      body,
		}
	}

	zero := 0
	if tr.Version == "" || binding.Version == "" || binding.Name == "" || binding.ContractIRHash == "" || binding.SystemName == "" {
		return makeReceipt(VerdictIncomplete, 0, nil, &zero, "binding.missing", "missing trace or binding identity")
	}
	if tr.Version != TraceVersion || binding.Version != TraceVersion || binding.ContractIRHash != irHash || binding.SystemName != s.Name || !validBindingName(binding.Name) {
		return makeReceipt(VerdictInvalid, 0, nil, &zero, "binding.identity", "unsupported version or conflicting binding")
	}
	if len(tr.Steps) == 0 {
		z := 0
		return makeReceipt(VerdictIncomplete, 0, nil, &z, "", "empty trace segment")
	}

	conforming := 0
	var excluded []int
	var prevPost State
	var firstExclusion string

	for i, step := range tr.Steps {
		idx := i
		// 1. Check contiguous index and pre-state availability.
		if step.Index != i || step.Pre == nil {
			return makeReceipt(VerdictIncomplete, conforming, excluded, &idx, "", "missing step index or pre-state observation")
		}
		// 2. Check adjacent state continuity.
		if prevPost != nil && !statesEqual(s, prevPost, step.Pre) {
			return makeReceipt(VerdictViolates, conforming, excluded, &idx, "binding.continuity", "adjacent post-state does not match next pre-state")
		}
		// 3. Validate observed pre-state against declared domains and invariants.
		if phase, target := s.ValidateState(step.Pre); phase != "" {
			return makeReceipt(VerdictViolates, conforming, excluded, &idx, "binding.pre_state."+phase+"."+target, "observed pre-state outside contract state invariant")
		}

		// 4. Evaluate admission (shape, domain, assumptions, requirements).
		inputs := step.Inputs
		if inputs == nil {
			return makeReceipt(VerdictIncomplete, conforming, excluded, &idx, "", "missing request observation")
		}
		feat, early := s.checkAdmission(step.Feature, step.Pre, inputs)
		if early != nil && (early.Status == StatusInvalidRequest || early.Status == StatusOutOfDomain) {
			return makeReceipt(VerdictInvalid, conforming, excluded, &idx, string(early.Status)+"."+early.Target, "request outside the replay claim")
		}
		for _, group := range []struct {
			phase, owner string
			claims       []Claim
		}{
			{"assume", "environment", feat.Assumptions}, {"requires", "caller", feat.Requirements},
		} {
			if early != nil && early.Phase == "assume" && group.phase == "requires" {
				break
			}
			for _, cl := range group.claims {
				p := Premise{i, group.owner, cl.Label, "Observed"}
				if early != nil && early.Phase == group.phase && early.Target == cl.Label {
					p.Basis = "Failed"
				}
				premises = append(premises, p)
				if p.Basis == "Failed" {
					break
				}
			}
		}
		if step.Response != nil && !step.Response.validShape() {
			return makeReceipt(VerdictInvalid, conforming, excluded, &idx, "binding.response", "malformed response tag or payload")
		}
		if early != nil {
			// Clean exclusion check: must report matching exclusion label and preserve state stasis.
			excluded = append(excluded, i)
			wantKey := early.FailureKey()
			if firstExclusion == "" {
				firstExclusion = wantKey
			}
			// Each observation can independently disprove the binding. Both
			// are required to establish a clean exclusion and continue.
			if step.Response != nil && (step.Response.Kind != "Excluded" || step.Response.FailureKey != wantKey) {
				return makeReceipt(VerdictViolates, conforming, excluded, &idx, "binding.response", "observed response does not match expected exclusion "+wantKey)
			}
			if step.Post != nil && !statesEqual(s, step.Pre, step.Post) {
				return makeReceipt(VerdictViolates, conforming, excluded, &idx, "binding.stasis", "observed state changed on excluded request")
			}
			if step.Post == nil || step.Response == nil {
				return makeReceipt(VerdictIncomplete, conforming, excluded, &idx, "", "missing post-state or response on excluded step")
			}
			prevPost = step.Post
			continue
		}

		// 5. Admitted request: require complete observation and judge against contract.
		if step.Response == nil {
			return makeReceipt(VerdictIncomplete, conforming, excluded, &idx, "", "missing response on admitted step")
		}
		if step.Response.Kind == "Failed" {
			return makeReceipt(VerdictViolates, conforming, excluded, &idx, "provider.failed", "explicit provider failure on admitted request")
		}
		if step.Response.Kind != "Ok" {
			return makeReceipt(VerdictViolates, conforming, excluded, &idx, "binding.response", "expected Ok response on admitted request")
		}
		if step.Post == nil {
			return makeReceipt(VerdictIncomplete, conforming, excluded, &idx, "", "missing post-state on admitted step")
		}
		resVal := step.Response.Value
		obs := s.Observe(feat.Name, step.Pre, inputs, Observation{Result: &resVal, Post: step.Post})
		switch obs.Status {
		case StatusConforms:
			conforming++
			prevPost = step.Post
		case StatusViolates:
			return makeReceipt(VerdictViolates, conforming, excluded, &idx, obs.FailureKey(), "observed step violates contract")
		default:
			return makeReceipt(VerdictIncomplete, conforming, excluded, &idx, obs.FailureKey(), "incomplete observation judgment")
		}
	}

	if conforming == 0 {
		return makeReceipt(VerdictExcluded, 0, excluded, nil, firstExclusion, "all observed steps were cleanly excluded")
	}
	return makeReceipt(VerdictConforms, conforming, excluded, nil, "", "")
}

func validBindingName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		if !isASCIIIdentCont(name[i]) && !strings.ContainsRune(".-/:", rune(name[i])) {
			return false
		}
	}
	return true
}

func (r ObservedResponse) validShape() bool {
	v := r.Value
	empty := v.Kind == "" && v.Int == nil && !v.Bool && v.Fields == nil && v.TypeName == "" && v.CaseName == ""
	switch r.Kind {
	case "Ok":
		return r.FailureKey == "" && v.Kind != ""
	case "Failed":
		return empty && r.FailureKey == ""
	case "Excluded":
		phase, label, ok := strings.Cut(r.FailureKey, ".")
		if !empty || !ok || (phase != "assume" && phase != "requires") || label == "" || !isASCIIAlpha(label[0]) || keywords[label] {
			return false
		}
		for i := 1; i < len(label); i++ {
			if !isASCIIIdentCont(label[i]) {
				return false
			}
		}
		return true
	}
	return false
}

// ParseTrace parses a plain-text zero-JSON SCON 0.1 trace file:
//
//	scon-trace 0.1
//	binding <name> [contract_ir_hash]
//	<index> | <pre-state or - or ?> | <feature> | <inputs or - or ?> | <response or ?> | <post-state or - or ?>
//
// Responses are: Ok(), Ok(<value>), Excluded:<phase>.<label>, Failed, or ?.
func (s *System) ParseTrace(raw []byte) (*Trace, error) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !utf8.Valid(raw) || strings.ContainsAny(text, "\r\x00") {
		return nil, fmt.Errorf("trace: invalid text encoding")
	}
	lines := strings.Split(text, "\n")

	tr := &Trace{
		Binding: Binding{
			Version: TraceVersion,

			SystemName:     s.Name,
			ContractIRHash: s.ContractIRHash(),
		},
	}

	headerSeen := false
	for lineNo, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") {
			continue
		}
		if !headerSeen {
			if line != "scon-trace 0.1" {
				return nil, fmt.Errorf("trace:%d: expected header 'scon-trace 0.1', got %q", lineNo+1, line)
			}
			tr.Version = TraceVersion
			headerSeen = true
			continue
		}
		if strings.HasPrefix(line, "binding ") {
			fields := strings.Fields(line)
			if tr.Binding.Name != "" || len(tr.Steps) > 0 || (len(fields) != 2 && len(fields) != 3) || !validBindingName(fields[1]) {
				return nil, fmt.Errorf("trace:%d: expected exactly one binding before any steps", lineNo+1)
			}
			tr.Binding.Name = fields[1]
			if len(fields) == 3 {
				if fields[2] != tr.Binding.ContractIRHash {
					return nil, fmt.Errorf("trace:%d: contract IR hash mismatch", lineNo+1)
				}
				tr.Binding.ExplicitPin = true
			}
			continue
		}
		if tr.Binding.Name == "" {
			return nil, fmt.Errorf("trace:%d: missing binding", lineNo+1)
		}

		cols := strings.Split(line, "|")
		if len(cols) != 6 {
			return nil, fmt.Errorf("trace:%d: expected 6 '|'-separated columns, got %d", lineNo+1, len(cols))
		}
		for i := range cols {
			cols[i] = strings.TrimSpace(cols[i])
		}

		idx, err := strconv.Atoi(cols[0])
		if err != nil || idx < 0 {
			return nil, fmt.Errorf("trace:%d: invalid step index %q", lineNo+1, cols[0])
		}
		pre, err := s.parseTraceState(cols[1])
		if err != nil {
			return nil, fmt.Errorf("trace:%d: pre-state: %w", lineNo+1, err)
		}
		featName := cols[2]
		feat, ok := s.featureMap[featName]
		if !ok {
			return nil, fmt.Errorf("trace:%d: unknown feature %q", lineNo+1, featName)
		}
		inputs, err := s.parseTraceInputs(feat, cols[3])
		if err != nil {
			return nil, fmt.Errorf("trace:%d: inputs: %w", lineNo+1, err)
		}
		resp, err := s.parseTraceResponse(feat, cols[4])
		if err != nil {
			return nil, fmt.Errorf("trace:%d: response: %w", lineNo+1, err)
		}
		post, err := s.parseTraceState(cols[5])
		if err != nil {
			return nil, fmt.Errorf("trace:%d: post-state: %w", lineNo+1, err)
		}

		tr.Steps = append(tr.Steps, TraceStepRecord{
			Index:    idx,
			Pre:      pre,
			Feature:  featName,
			Inputs:   inputs,
			Response: resp,
			Post:     post,
		})
	}

	if !headerSeen {
		return nil, fmt.Errorf("trace: missing 'scon-trace 0.1' header")
	}
	if tr.Binding.Name == "" {
		return nil, fmt.Errorf("trace: missing binding")
	}
	return tr, nil
}

func (s *System) parseTraceState(col string) (State, error) {
	if col == "?" {
		return nil, nil
	}
	if col == "-" || col == "{}" {
		if len(s.States) != 0 {
			return nil, fmt.Errorf("empty state '-' supplied for stateful system %s", s.Name)
		}
		return State{}, nil
	}
	st := make(State, len(s.States))
	for _, entry := range splitTopLevel(col, ',') {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			return nil, fmt.Errorf("empty field in observation")
		}
		k, vStr, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("expected field=value, got %q", entry)
		}
		k = strings.TrimSpace(k)
		decl, exists := s.stateMap[k]
		if !exists {
			return nil, fmt.Errorf("unknown state field %q", k)
		}
		v, err := s.ParseValue(decl.Domain, vStr)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", k, err)
		}
		if _, dup := st[k]; dup {
			return nil, fmt.Errorf("duplicate state field %q", k)
		}
		st[k] = v
	}
	return st, nil
}

func (s *System) parseTraceInputs(feat Feature, col string) (map[string]Value, error) {
	if col == "?" {
		return nil, nil
	}
	if col == "-" || col == "{}" {
		return map[string]Value{}, nil
	}
	inDom := make(map[string]Domain, len(feat.Inputs))
	for _, in := range feat.Inputs {
		inDom[in.Name] = in.Domain
	}
	out := make(map[string]Value, len(feat.Inputs))
	for _, entry := range splitTopLevel(col, ',') {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			return nil, fmt.Errorf("empty field in observation")
		}
		k, vStr, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("expected param=value, got %q", entry)
		}
		k = strings.TrimSpace(k)
		dom, exists := inDom[k]
		if !exists {
			return nil, fmt.Errorf("unknown input %q for feature %s", k, feat.Name)
		}
		v, err := s.ParseValue(dom, vStr)
		if err != nil {
			return nil, fmt.Errorf("input %s: %w", k, err)
		}
		if _, dup := out[k]; dup {
			return nil, fmt.Errorf("duplicate input %q", k)
		}
		out[k] = v
	}
	return out, nil
}

func (s *System) parseTraceResponse(feat Feature, col string) (*ObservedResponse, error) {
	if col == "?" {
		return nil, nil
	}
	if col == "Failed" {
		return &ObservedResponse{Kind: "Failed"}, nil
	}
	if key, ok := strings.CutPrefix(col, "Excluded:"); ok {
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, fmt.Errorf("Excluded response requires phase.label")
		}
		r := &ObservedResponse{Kind: "Excluded", FailureKey: key}
		if !r.validShape() {
			return nil, fmt.Errorf("malformed exclusion key")
		}
		return r, nil
	}
	if col == "Ok" || col == "Ok()" {
		if feat.ResultDomain.Kind != "unit" {
			return nil, fmt.Errorf("feature %s expects a non-Unit Ok(value) payload", feat.Name)
		}
		return &ObservedResponse{Kind: "Ok", Value: UnitValue()}, nil
	}
	if strings.HasPrefix(col, "Ok(") && strings.HasSuffix(col, ")") {
		inner := strings.TrimSuffix(strings.TrimPrefix(col, "Ok("), ")")
		v, err := s.ParseValue(feat.ResultDomain, inner)
		if err != nil {
			return nil, err
		}
		return &ObservedResponse{Kind: "Ok", Value: v}, nil
	}
	return nil, fmt.Errorf("invalid response %q", col)
}

// splitTopLevel splits s on sep while ignoring separators inside {...}.
func splitTopLevel(s string, sep byte) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		case sep:
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	return parts
}
