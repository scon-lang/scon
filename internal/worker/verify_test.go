package worker

import (
	"strings"
	"testing"

	"github.com/scon-lang/scon/internal/typed"
)

func TestRejectIncompleteRows(t *testing.T) {
	cases := func(yield func(int64, typed.ScalarDecision) bool) {
		for x := int64(0); x < 2; x++ {
			if !yield(x, typed.ScalarDecision{Status: "OK", Output: "500"}) {
				return
			}
		}
	}
	first := "0\tOK\t500\t\n"
	second := "1\tOK\t500\t\n"
	for _, bad := range []string{"", first, second, "0\tOK\tx\t\n", first + first, first + second + second} {
		r := Report{Targets: []Target{{Language: "go"}, {Language: "python"}}}
		procs := []*process{{rows: scanner(strings.NewReader(first + second))}, {rows: scanner(strings.NewReader(bad))}}
		err := r.compare(t.Context(), procs, cases)
		if err == nil || !strings.Contains(err.Error(), "python") || r.Targets[0].Matched != r.Visited {
			t.Fatal("invalid stream", bad, err, r)
		}
	}
}
