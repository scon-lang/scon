package typed

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../../examples/typed/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func graphFiles(t *testing.T) ([]byte, []byte, []byte) {
	t.Helper()
	return fixture(t, "checkout.scon"), fixture(t, "discount.scon"), fixture(t, "shipping.scon")
}

func change(t *testing.T, data []byte, old, next string) []byte {
	t.Helper()
	if !strings.Contains(string(data), old) {
		t.Fatalf("fixture missing %s", old)
	}
	return []byte(strings.Replace(string(data), old, next, 1))
}

func TestCheckout(t *testing.T) {
	root, discount, shipping := graphFiles(t)
	c, err := Load(root, shipping, discount)
	if err != nil {
		t.Fatal(err)
	}
	s := c.Summary()
	if s.Contracts != 3 || s.Examples != 8 || s.Status != "TYPECHECKED" {
		t.Fatal(s)
	}
	// Cross policy thresholds, membership and delivery options with an independent oracle.
	for _, subtotal := range []int{0, 1, 4999, 5000, 5001, 9999, 10000, 10001, 10009, 10010, 1000000} {
		for _, member := range []bool{false, true} {
			for _, active := range []bool{false, true} {
				for _, pickup := range []bool{false, true} {
					tier, ts := "guest", "2026-12-31T23:59:59Z"
					if member {
						tier = "member"
					}
					if active {
						ts = "2027-01-01T00:00:00Z"
					}
					amount := func(n int) string { return fmt.Sprintf("%d.%02d", n/100, n%100) }
					data := fmt.Sprintf(`{"subtotal":{"currency":"HKD","amount":%q},"tier":%q,"ordered_at":%q,"pickup":%t}`, amount(subtotal), tier, ts, pickup)
					total := subtotal
					if active && member && subtotal >= 10000 {
						total = (9*subtotal + 9) / 10
					}
					if !pickup && subtotal < 5000 {
						total += 500
					}
					d, err := c.Evaluate([]byte(data))
					if err != nil || d.Status != "OK" || d.Digest != s.Digest || !reflect.DeepEqual(d.Output, object{"currency": "HKD", "amount": amount(total)}) {
						t.Fatalf("%s expected %d got %+v %v", data, total, d, err)
					}
				}
			}
		}
	}
}

func TestInvalidInput(t *testing.T) {
	root, a, b := graphFiles(t)
	c, err := Load(root, a, b)
	if err != nil {
		t.Fatal(err)
	}
	data := fixture(t, "order.json")
	for _, pair := range [][2]string{
		{"HKD", "USD"}, {"100.01", "100.1"}, {"100.01", "100.010"}, {"100.01", "0100.01"},
		{"100.01", "-10.00"}, {`"100.01"`, "100.01"}, {"member", "gold"},
		{"false", `"false"`}, {"false", "null"}, {"false", `false,"pickup":true`},
		{"pickup", "PickUp"}, {"false", `false,"extra":true`},
		{"2027-01-01", "2027-02-29"}, {"00Z", "00+00:00"}, {"00Z", "00.000Z"}, {"00Z", "60Z"},
	} {
		d, err := c.Evaluate(change(t, data, pair[0], pair[1]))
		if err == nil || d.Output != nil {
			t.Errorf("accepted %q", pair)
		}
	}
	d, err := c.Evaluate(change(t, data, "100.01", "10000.01"))
	if err != nil || d.Status != "OUT_OF_DOMAIN" || d.Output != nil {
		t.Fatal(d, err)
	}
}

func TestGraphChecks(t *testing.T) {
	root, a, b := graphFiles(t)
	for _, deps := range [][][]byte{{a}, {a, a, b}, {append(a, ' '), b}} {
		if _, err := Load(root, deps...); err == nil {
			t.Fatal("accepted missing, duplicate or changed dependency")
		}
	}
	if _, err := Load(a, b); err == nil {
		t.Fatal("unreferenced file")
	}
	for _, tc := range []struct{ old, next, want string }{
		{"member_price", "member_other", "identity mismatch"},
		{`"call", "delivery"`, `"call", "unknown"`, "undeclared import"},
		{`"decimal", "0.10"`, `"decimal", "1.01"`, "range exceeds"},
		{`"decimal", "0.10"`, `"decimal", "0.1"`, "incompatible types"},
		{`"money", "HKD"`, `"money", "USD"`, "incompatible types"},
		{`"get", "input", "pickup"`, `"get", "input", "subtotal"`, "boolean predicate"},
		{`"get", "input", "tier"`, `"get", "input", "unknown"`, "unknown field"},
		{`"tier"], "member"`, `"tier"], "gold"`, "unknown enum member"},
		{"10005.00", "10000.00", "range exceeds"},
		{"90.01", "90.02", "example 2 failed"},
		{`"members": ["guest", "member"]`, `"members": ["member", "member"]`, "duplicate enum"},
		{`"pickup": {"type": "Boolean"}`, `"pickup": {"type": "Boolean","extra": true}`, "unexpected field"},
	} {
		_, err := Load(change(t, root, tc.old, tc.next), a, b)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("change %q: expected %q, got %v", tc.next, tc.want, err)
		}
	}
}

func TestTypeRules(t *testing.T) {
	input := typ{kind: "Integer", lo: 1, hi: 4}
	for _, tc := range []struct {
		expr string
		want any
	}{
		{`["sub","input",["integer","1"]]`, int64(2)},
		{`["add","input",["integer","1"]]`, int64(4)},
		{`["if",true,["integer","7"],"input"]`, int64(7)},
		{`["discount_floor",["money","HKD","92233720368547758.07"],["decimal","0.50"]]`, int64(math.MaxInt64/2 + 1)},
		{`["record",{"amount":["decimal","0.10"],"ok":false}]`, object{"amount": int64(10), "ok": false}},
		{`["if",false,["decimal","1.0"],["integer","1"]]`, nil},
		{`["sub","input",["integer","2"]]`, nil},
		{`["add","input",["integer","9223372036854775807"]]`, nil},
		{`["add",["money","HKD","1.00"],["money","USD","1.00"]]`, nil},
		{`["if",true,"input",["clock"]]`, nil},
		{`["discount_floor",["money","HKD","100.00"],["decimal","1.01"]]`, nil},
		{`["datetime","2026-02-29T23:59:59Z"]`, nil},
	} {
		var v any
		if err := json.Unmarshal([]byte(tc.expr), &v); err != nil {
			t.Fatal(err)
		}
		c := compiler{input: input}
		e, err := c.compile(v)
		if tc.want == nil {
			if err == nil {
				t.Errorf("accepted %s", tc.expr)
			}
		} else if err != nil || !reflect.DeepEqual(e.run(frame{input: int64(3)}), tc.want) {
			t.Errorf("%s: %v", tc.expr, err)
		}
	}
}

func TestNominalEnumeration(t *testing.T) {
	enums := enumRegistry{}
	decl := object{"type": "Enum", "name": "test/level", "members": []any{"a", "b"}}
	a, err := enums.parse(decl)
	if err != nil {
		t.Fatal(err)
	}
	decl["members"] = []any{"b", "a"}
	b, err := enums.parse(decl)
	if err != nil || accepts(a, b) != nil {
		t.Fatal("member order changed type")
	}
	decl["name"] = "test/other"
	other, err := enums.parse(decl)
	if err != nil || accepts(a, other) == nil {
		t.Fatal("different enum identities must not mix")
	}
	decl["members"] = []any{"b"}
	if _, err := enums.parse(decl); err == nil {
		t.Fatal("accepted conflicting definition")
	}
}
