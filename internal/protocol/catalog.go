// Package protocol implements the local, read-only SCON Protocol.
// A catalog holds only snapshots selected by the operator at startup.
package protocol

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/scon-lang/scon/internal/compare"
	"github.com/scon-lang/scon/internal/scalar"
)

const Protocol = "scon-protocol/draft-1"

type Catalog struct {
	entries map[string]*scalar.Contract
	list    []Summary
}

type Summary struct {
	Status   string `json:"status"`
	Rule     string `json:"rule"`
	Revision string `json:"revision"`
	SHA256   string `json:"contract_sha256"`
	Min      string `json:"min"`
	Max      string `json:"max"`
	Checked  string `json:"inputs_checked"`
}

type Listing struct {
	Protocol      string    `json:"protocol"`
	Specification string    `json:"specification"`
	Profile       string    `json:"profile"`
	Contracts     []Summary `json:"contracts"`
}

type Artifact struct {
	SHA256 string `json:"contract_sha256"`
	Source string `json:"source"`
}

type Decision struct {
	Status string   `json:"status"`
	SHA256 string   `json:"contract_sha256"`
	Input  string   `json:"input"`
	Output string   `json:"output,omitempty"`
	Steps  []string `json:"steps,omitempty"`
}

type Comparison struct {
	Status           string `json:"status"`
	SHA256           string `json:"contract_sha256"`
	Input            string `json:"input"`
	Legacy           string `json:"legacy"`
	Candidate        string `json:"candidate"`
	Expected         string `json:"expected"`
	LegacyMatches    bool   `json:"legacy_matches_contract"`
	CandidateMatches bool   `json:"candidate_matches_contract"`
	Agree            bool   `json:"implementations_agree"`
}

func New(contracts ...*scalar.Contract) (*Catalog, error) {
	c := &Catalog{entries: map[string]*scalar.Contract{}}
	revisions := map[string]string{}
	for _, r := range contracts {
		if r == nil || r.SHA256() == "" {
			return nil, errors.New("ARTIFACT_ERROR: missing validated contract")
		}
		id := r.Rule() + "@" + r.Revision()
		if prev, ok := revisions[id]; ok && prev != r.SHA256() {
			return nil, fmt.Errorf("ARTIFACT_ERROR: conflicting snapshots for %s", id)
		}
		if _, ok := c.entries[r.SHA256()]; ok {
			continue
		}
		revisions[id] = r.SHA256()
		c.entries[r.SHA256()] = r
		c.list = append(c.list, summary(r))
	}
	if len(c.list) == 0 {
		return nil, errors.New("ARTIFACT_ERROR: empty catalog")
	}
	return c, nil
}

func decimal(x int64) string { return strconv.FormatInt(x, 10) }
func amount(s string) (int64, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 || decimal(n) != s {
		return 0, errors.New("INVALID_REQUEST: expected canonical nonnegative int64 string")
	}
	return n, nil
}
func summary(r *scalar.Contract) Summary {
	lo, hi := r.Domain()
	return Summary{Status: "VALID", Rule: r.Rule(), Revision: r.Revision(), SHA256: r.SHA256(), Min: decimal(lo), Max: decimal(hi), Checked: decimal(hi - lo + 1)}
}

func (c *Catalog) List() Listing {
	return Listing{Protocol: Protocol, Specification: scalar.Specification, Profile: scalar.Profile, Contracts: append([]Summary(nil), c.list...)}
}

func (c *Catalog) lookup(hash string) (*scalar.Contract, error) {
	r, ok := c.entries[hash]
	if !ok {
		return nil, errors.New("ARTIFACT_ERROR: unknown contract_sha256")
	}
	return r, nil
}

func (c *Catalog) Get(hash string) (Artifact, error) {
	r, err := c.lookup(hash)
	if err != nil {
		return Artifact{}, err
	}
	return Artifact{SHA256: hash, Source: r.Source()}, nil
}

func (c *Catalog) Validate(hash string) (Summary, error) {
	r, err := c.lookup(hash)
	if err != nil {
		return Summary{}, err
	}
	return summary(r), nil
}

func (c *Catalog) Evaluate(hash, input string) (Decision, error) {
	r, err := c.lookup(hash)
	if err != nil {
		return Decision{}, err
	}
	x, err := amount(input)
	if err != nil {
		return Decision{}, err
	}
	d := Decision{SHA256: hash, Input: input}
	y, steps, err := r.Explain(x)
	if errors.Is(err, scalar.ErrDomain) {
		d.Status = "OUT_OF_DOMAIN"
		return d, nil
	}
	if err != nil {
		return Decision{}, err
	}
	d.Status = "OK"
	d.Output = decimal(y)
	d.Steps = steps
	return d, nil
}

// Compare checks supplied observations. It never executes the caller's code.
func (c *Catalog) Compare(hash, input, legacy, candidate string) (Comparison, error) {
	r, err := c.lookup(hash)
	if err != nil {
		return Comparison{}, err
	}
	x, err := amount(input)
	if err != nil {
		return Comparison{}, err
	}
	a, err := amount(legacy)
	if err != nil {
		return Comparison{}, err
	}
	b, err := amount(candidate)
	if err != nil {
		return Comparison{}, err
	}
	rows := func(y int64) []compare.Result { return []compare.Result{{Input: x, Output: y}} }
	result := compare.Sample(r, []int64{x}, rows(a), rows(b))
	if result.Status == compare.Inconclusive {
		return Comparison{}, errors.New("OUT_OF_DOMAIN: " + result.Problem)
	}
	expected := legacy
	if len(result.Failures) > 0 {
		expected = decimal(result.Failures[0].Expected)
	}
	return Comparison{Status: result.Status, SHA256: hash, Input: input, Legacy: legacy, Candidate: candidate, Expected: expected,
		LegacyMatches: result.LegacyViolations == 0, CandidateMatches: result.CandidateViolations == 0, Agree: result.Different == 0}, nil
}
