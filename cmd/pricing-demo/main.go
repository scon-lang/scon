// Command pricing-demo runs the in-memory discount demonstration.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/scon-lang/scon/internal/compare"
	"github.com/scon-lang/scon/internal/contract"
)

func main() {
	code, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(code)
}

func run() (int, error) {
	policy := flag.String("contract", "examples/discount/contract.yaml", "discount policy")
	fixture := flag.String("inputs", "examples/discount/sample.json", "JSON array of sample inputs")
	scenario := flag.String("demo", "broken", "in-memory demo: broken, fixed, shared, truncated")
	flag.Parse()
	if flag.NArg() != 0 {
		return 2, errors.New("unexpected arguments")
	}
	f, err := os.Open(*policy)
	if err != nil {
		return 2, err
	}
	defer f.Close()
	c, err := contract.Load(f)
	if err != nil {
		return 2, err
	}
	data, err := os.ReadFile(*fixture)
	if err != nil {
		return 2, err
	}
	var raw []*int64
	if err = json.Unmarshal(data, &raw); err != nil {
		return 2, err
	}
	switch *scenario {
	case "broken", "fixed", "shared", "truncated":
	default:
		return 2, errors.New("unknown demo scenario")
	}
	var inputs []int64
	var legacy, candidate []compare.Result
	for _, n := range raw {
		if n == nil {
			return 2, errors.New("null input")
		}
		x := *n
		inputs = append(inputs, x)
		a, b := x, x
		if x > 10000 || (x == 10000 && *scenario != "shared") {
			a -= x / 10
		}
		if x > 10000 || (x == 10000 && *scenario == "fixed") {
			b -= x / 10
		}
		legacy = append(legacy, compare.Result{Input: x, Output: a})
		candidate = append(candidate, compare.Result{Input: x, Output: b})
	}
	if *scenario == "truncated" && len(candidate) > 0 {
		candidate = candidate[:len(candidate)-1]
	}
	r := compare.Sample(c, inputs, legacy, candidate)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err = enc.Encode(struct {
		Demo string `json:"in_memory_demo"`
		compare.Report
	}{*scenario, r}); err != nil {
		return 2, err
	}
	switch r.Status {
	case compare.SampledPass:
		return 0, nil
	case compare.Mismatch:
		return 1, nil
	default:
		return 2, nil
	}
}
