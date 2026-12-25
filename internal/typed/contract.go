package typed

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/scon-lang/scon/internal/sconjson"
)

const (
	Specification = "scon/draft-2"
	Profile       = "typed-pricing/1"
	MaxBytes      = 65536
	MaxContracts  = 32
)

type Summary struct {
	Properties    int    `json:"properties_declared,omitempty"`
	Specification string `json:"specification"`
	Profile       string `json:"profile"`
	Rule          string `json:"rule"`
	Revision      string `json:"revision"`
	Digest        string `json:"contract_sha256"`
	Status        string `json:"status"`
	Contracts     int    `json:"contracts_checked"`
	Examples      int    `json:"examples_checked"`
}

type Contract struct {
	clauses       []*clause
	graphClauses  []*clause
	source        string
	summary       Summary
	input, output typ
	body          expr
	cost          int
}

func (c *Contract) Summary() Summary { return c.summary }
func (c *Contract) Source() string   { return c.source }

type Decision struct {
	Checks  []Check  `json:"checks,omitempty"`
	Failure *Failure `json:"failure,omitempty"`
	Digest  string   `json:"contract_sha256"`
	Status  string   `json:"status"`
	Output  any      `json:"output,omitempty"`
}

func (c *Contract) Evaluate(data []byte) (Decision, error) {
	if len(data) > MaxBytes {
		return Decision{}, errors.New("INVALID_REQUEST: input exceeds byte limit")
	}
	v, err := sconjson.Decode(data, true)
	if err != nil {
		return Decision{}, fmt.Errorf("INVALID_REQUEST: %w", err)
	}
	x, err := c.input.read(v)
	if errors.Is(err, errDomain) {
		return Decision{Digest: c.summary.Digest, Status: "OUT_OF_DOMAIN"}, nil
	}
	if err != nil {
		return Decision{}, fmt.Errorf("INVALID_REQUEST: %w", err)
	}
	log := &execution{}
	y := c.invoke(x, log)
	d := Decision{Digest: c.summary.Digest, Checks: log.checks, Failure: log.failure}
	switch {
	case c.excluded(log.failure):
		d.Status = "PRECONDITION_FAILED"
	case log.failure != nil:
		d.Status = "GUARANTEE_VIOLATION"
	default:
		d.Status = "OK"
		d.Output = c.output.wire(y)
	}
	return d, nil
}

type graph struct {
	specification string
	clauses       []*clause
	files         map[string][]byte
	identities    map[string]string
	loaded        map[string]*Contract
	enums         enumRegistry
	examples      int
}

// Load resolves only the supplied byte snapshots. The first one is the entry
// point. No import ever names a filesystem path or initiates a network fetch.
func Load(root []byte, dependencies ...[]byte) (*Contract, error) {
	if len(dependencies) >= MaxContracts {
		return nil, errors.New("too many contracts")
	}
	g := graph{files: map[string][]byte{}, identities: map[string]string{}, loaded: map[string]*Contract{}, enums: enumRegistry{}}
	var rootHash string
	for i, data := range append([][]byte{root}, dependencies...) {
		if len(data) > MaxBytes {
			return nil, errors.New("contract exceeds byte limit")
		}
		hash := fmt.Sprintf("%x", sha256.Sum256(data))
		if _, ok := g.files[hash]; ok {
			return nil, errors.New("duplicate artifact")
		}
		if i == 0 {
			rootHash = hash
		}
		g.files[hash] = data
	}
	c, err := g.resolve(rootHash)
	if err != nil {
		return nil, err
	}
	if len(g.loaded) != len(g.files) {
		return nil, errors.New("unreferenced contract supplied")
	}
	c.summary.Contracts = len(g.loaded)
	c.summary.Examples = g.examples
	c.graphClauses = g.clauses
	c.summary.Properties = len(g.clauses)
	return c, nil
}

func (g *graph) resolve(hash string) (*Contract, error) {
	if c, ok := g.loaded[hash]; ok {
		if c == nil {
			return nil, errors.New("cyclic contract import")
		}
		return c, nil
	}
	data, ok := g.files[hash]
	if !ok {
		return nil, fmt.Errorf("ARTIFACT_ERROR: missing dependency %q", hash)
	}
	g.loaded[hash] = nil
	v, err := sconjson.Decode(data, true)
	if err != nil {
		return nil, err
	}
	doc, _ := v.(object)
	spec := text(doc["specification"])
	if (spec != Specification && spec != GuaranteedSpecification) || doc["profile"] != Profile {
		return nil, errors.New("unsupported specification or profile")
	}
	if g.specification != "" && spec != g.specification {
		return nil, errors.New("mixed specification versions in contract graph")
	}
	g.specification = spec
	required := []string{"specification", "profile", "rule", "revision", "description", "imports", "input", "output", "expression", "examples"}
	if spec == GuaranteedSpecification {
		required = append(required, "guarantees")
	}
	m, err := sconjson.Object(v, required...)
	if err != nil {
		return nil, err
	}
	rule, revision := text(m["rule"]), text(m["revision"])
	revisionNumber, err := units(revision, 0)
	if !qualified.MatchString(rule) || len(rule) > 128 || err != nil || revisionNumber == 0 || text(m["description"]) == "" {
		return nil, errors.New("invalid identity or description")
	}
	id := rule + "@" + revision
	if prev := g.identities[id]; prev != "" && prev != hash {
		return nil, fmt.Errorf("conflicting artifacts for %s", id)
	}
	g.identities[id] = hash
	imports, ok := m["imports"].(object)
	if !ok {
		return nil, errors.New("expected import map")
	}
	comp := compiler{imports: map[string]*Contract{}}
	for _, alias := range keys(imports) {
		pin, err := sconjson.Object(imports[alias], "rule", "revision", "sha256")
		if err != nil || !identifier.MatchString(alias) {
			return nil, fmt.Errorf("invalid import %q", alias)
		}
		dep, err := g.resolve(text(pin["sha256"]))
		if err != nil {
			return nil, fmt.Errorf("%s import %s: %w", id, alias, err)
		}
		if dep.summary.Rule != pin["rule"] || dep.summary.Revision != pin["revision"] {
			return nil, fmt.Errorf("ARTIFACT_ERROR: identity mismatch for %s", alias)
		}
		comp.imports[alias] = dep
	}
	comp.input, err = g.enums.parse(m["input"])
	if err != nil {
		return nil, fmt.Errorf("%s input: %w", id, err)
	}
	output, err := g.enums.parse(m["output"])
	if err != nil {
		return nil, fmt.Errorf("%s output: %w", id, err)
	}
	body, err := comp.compile(m["expression"])
	if err != nil {
		return nil, fmt.Errorf("%s expression: %w", id, err)
	}
	if err := accepts(output, body.result); err != nil {
		return nil, fmt.Errorf("%s output: %w", id, err)
	}
	summary := Summary{Specification: spec, Profile: Profile, Rule: rule, Revision: revision, Digest: hash, Status: "TYPECHECKED"}
	var clauses []*clause
	if spec == GuaranteedSpecification {
		comp.output = output
		clauses, err = comp.guarantees(m["guarantees"], summary)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		g.clauses = append(g.clauses, clauses...)
	}
	examples, _ := m["examples"].([]any)
	if len(examples) == 0 {
		return nil, fmt.Errorf("%s needs examples", id)
	}
	if comp.cost > 10000 || len(examples) > 128 {
		return nil, errors.New("expression or example budget exceeded")
	}
	c := &Contract{input: comp.input, output: output, body: body, cost: comp.cost, source: string(data),
		summary: summary, clauses: clauses}
	seen := map[string]bool{}
	for i, item := range examples {
		ex, err := sconjson.Object(item, "input", "expected")
		if err != nil {
			return nil, err
		}
		key, _ := json.Marshal(ex["input"])
		if seen[string(key)] {
			return nil, fmt.Errorf("%s duplicate example %d", id, i+1)
		}
		seen[string(key)] = true
		input, err := c.input.read(ex["input"])
		if err != nil {
			return nil, fmt.Errorf("%s example %d input: %w", id, i+1, err)
		}
		want, err := c.output.read(ex["expected"])
		if err != nil {
			return nil, fmt.Errorf("%s example %d expected: %w", id, i+1, err)
		}
		log := &execution{}
		actual := c.invoke(input, log)
		if f := log.failure; f != nil {
			return nil, fmt.Errorf("%s example %d violates %s %s.%s", id, i+1, f.Property.Rule, f.Property.Phase, f.Property.Name)
		}
		if !reflect.DeepEqual(want, actual) {
			return nil, fmt.Errorf("%s example %d failed", id, i+1)
		}
		g.examples++
	}
	g.loaded[hash] = c
	return c, nil
}
