package scalar

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestDiscount(t *testing.T) {
	data, err := os.ReadFile("../../examples/discount.scon")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if c.SHA256() != "5f89a83438372aab97a6bcf9b8e0385dc513e78d89aab635a1a8dbeb9d39b5f4" {
		t.Fatal("revision 1 bytes changed")
	}
	for x, want := range map[int64]int64{0: 0, 9999: 9999, 10000: 9000, 10001: 9001, 10009: 9009, 10010: 9009, 1000000: 900000} {
		y, steps, err := c.Explain(x)
		if err != nil || y != want {
			t.Fatal(x, y, err)
		}
		if x < 10000 && len(steps) != 1 || x >= 10000 && len(steps) != 3 {
			t.Fatal(steps)
		}
	}
	for _, x := range []int64{-1, 1000001} {
		if _, err := c.Evaluate(x); !errors.Is(err, ErrDomain) {
			t.Fatal(x, err)
		}
	}
}

const fixture = `{
 "specification":"scon/draft-1","profile":"integer-pricing/1","rule":"test/identity",
 "revision":"1","description":"Identity",
 "input":{"name":"x","unit":"cent","min":"0","max":"3"},
 "output":{"name":"y","unit":"cent","min":"0","max":"3"},
 "expression":"input","examples":[{"input":"0","expected":"0"}]
}`

func TestReject(t *testing.T) {
	if _, err := Load([]byte(fixture)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		old, next   string
		unsupported bool
	}{
		{`"revision":"1"`, `"revision":"1","revis\u0069on":"2"`, false},
		{`"revision":"1"`, `"revision":1`, false},
		{`"revision":"1"`, `"revision":null`, false},
		{`"revision":"1"`, `"revision":"0"`, false},
		{`"revision"`, `"Revision"`, false},
		{`"name":"x"`, `"name":"x","extra":"yes"`, false},
		{`"cent"`, `"units"`, false},
		{`"max":"3"`, `"max":"03"`, false},
		{`"min":"0"`, `"min":"4"`, false},
		{`"min":"0"`, `"min":"1"`, false},
		{`"Identity"`, `"\ud800"`, false},
		{`"Identity"`, "\"\xff\"", false},
		{`"expected":"0"`, `"expected":"1"`, false},
		{`"expected":"0"`, `"expected":"0"},{"input":"0","expected":"0"`, false},
		{`"expression":"input"`, `"expression":["sub","0","input"]`, false},
		{`"expression":"input"`, `"expression":["if",["ge","input","0"],"input",["div_floor","input","0"]]`, false},
		{`"expression":"input"`, `"expression":["time"]`, true},
		{`"max":"3"`, `"max":"9223372036854775807"`, true},
		{`"integer-pricing/1"`, `"integer-pricing/2"`, true},
		{`"scon/draft-1"`, `"scon/draft-2"`, true},
		{fixture, fixture + fixture, false},
		{fixture, strings.Repeat(" ", MaxBytes+1), true},
	} {
		s := strings.Replace(fixture, tc.old, tc.next, 1)
		if c, err := Load([]byte(s)); c != nil || err == nil || errors.Is(err, ErrUnsupported) != tc.unsupported {
			t.Errorf("%q -> %q: %v", tc.old, tc.next, err)
		}
	}
}
