package core_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/scon-lang/scon/internal/core"
)

func TestNativeExchange(t *testing.T) {
	dir := t.TempDir()
	save := func(name, contents string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	run := func(status int, args ...string) string {
		t.Helper()
		var buf bytes.Buffer
		err := core.RunCLI(args, &buf)
		got := 0
		if errors.Is(err, core.ErrBlocked) {
			got = 1
		} else if err != nil {
			got = 2
		}
		if got != status || (status == 2 && buf.Len() != 0) || strings.Contains(buf.String(), dir) {
			t.Fatalf("%s: status %d, want %d, error %v, output %q", args[0], got, status, err, buf.String())
		}
		return buf.String()
	}
	source := save("counter.scon", counterScon)
	alias := save("alias.scon", counterScon+"\n")
	router := save("router.scon", routerScon)
	catalog := run(0, "discover", router, source, router)
	if catalog != run(0, "discover", source, router) || strings.Count(catalog, "\ncontract ") != 2 {
		t.Fatal("discovery depends on ordering or duplicates")
	}
	path := save("catalog", catalog)
	run(0, "check-catalog", path, source, router)
	run(2, "check-catalog", path, source)
	run(2, "discover", source, alias)
	run(2, "discover", source, save("bad.scon", "scon 9.0\n"))
	run(2, "check-catalog", path)
	run(2, "check-evidence", source, "--lean")
	run(2, "evidence", source, "--lean", path)
	run(2, "evidence", router, "--lean")

	prefix := "scon-trace 0.1\nbinding example\n0|n=0|inc|-|Ok()|"
	ok := save("ok.trace", prefix+"n=1")
	bad := save("bad.trace", prefix+"n=0")
	gap := save("gap.trace", prefix+"?")
	for _, tc := range []struct {
		arg, verdict string
		status       int
	}{{ok, "Conforms", 0}, {bad, "Violates", 1}, {gap, "Incomplete", 1}, {"--lean", "Open", 1}} {
		raw := run(tc.status, "evidence", source, tc.arg)
		p := save("packet", raw)
		if got := run(tc.status, "check-evidence", source, tc.arg, p); got != "evidence=Matched\nverdict="+tc.verdict+"\n" {
			t.Fatalf("wrong regeneration result: %s", got)
		}
		run(2, "check-evidence", alias, tc.arg, p)
		run(2, "check-evidence", source, tc.arg, save("truncated", raw[:len(raw)-1]))
	}
}
