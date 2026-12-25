// Package typed implements the SCON Draft 2 and 3 typed-pricing previews.
package typed

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/scon-lang/scon/internal/sconjson"
)

type object = map[string]any

var (
	identifier = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	qualified  = regexp.MustCompile(`^[a-z][a-z0-9.-]*/[a-z][a-z0-9_-]*$`)
	currency   = regexp.MustCompile(`^[A-Z]{3}$`)
	unsigned   = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
	errDomain  = errors.New("OUT_OF_DOMAIN")
)

// Numeric intervals are inclusive, in units of 10^-scale. Values are int64,
// bool, canonical UTC or enum strings, or maps of these internal values.
type typ struct {
	kind, tag string
	scale     int
	lo, hi    int64
	members   []string
	fields    map[string]typ
}

var boolean = typ{kind: "Boolean"}
var dateTime = typ{kind: "DateTime"}

func text(v any) string                   { s, _ := v.(string); return s }
func keys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
func validTime(s string) bool {
	const layout = "2006-01-02T15:04:05Z"
	t, err := time.Parse(layout, s)
	return err == nil && t.Year() > 0 && t.Format(layout) == s
}

func units(v any, scale int) (int64, error) {
	s := text(v)
	whole, part, dot := strings.Cut(s, ".")
	if !unsigned.MatchString(whole) || dot != (scale != 0) || len(part) != scale {
		return 0, fmt.Errorf("expected nonnegative amount with scale %d", scale)
	}
	for _, r := range part {
		if r < '0' || r > '9' {
			return 0, errors.New("invalid fractional digits")
		}
	}
	n, err := strconv.ParseInt(whole+part, 10, 64)
	if err != nil {
		return 0, errors.New("amount exceeds int64 units")
	}
	return n, nil
}

func format(n int64, scale int) string {
	if scale == 0 {
		return strconv.FormatInt(n, 10)
	}
	s := fmt.Sprintf("%0*d", scale+1, n)
	return s[:len(s)-scale] + "." + s[len(s)-scale:]
}

// Enum identities are shared throughout the dependency graph.
type enumRegistry map[string][]string

func (enums enumRegistry) parse(v any) (typ, error) {
	m, _ := v.(object)
	t := typ{kind: text(m["type"])}
	required := []string{"type"}
	switch t.kind {
	case "Integer", "Decimal", "Money":
		required = append(required, "min", "max")
		if t.kind != "Integer" {
			required = append(required, "scale")
			scale, err := units(m["scale"], 0)
			if err != nil || scale > 9 {
				return typ{}, errors.New("scale must be 0 through 9")
			}
			t.scale = int(scale)
		}
		if t.kind == "Money" {
			required = append(required, "currency")
			t.tag = text(m["currency"])
			if !currency.MatchString(t.tag) {
				return typ{}, errors.New("invalid currency")
			}
		}
		lo, err := units(m["min"], t.scale)
		if err != nil {
			return typ{}, err
		}
		hi, err := units(m["max"], t.scale)
		if err != nil || lo > hi {
			return typ{}, errors.New("invalid numeric range")
		}
		t.lo, t.hi = lo, hi
	case "DateTime", "Boolean":
	case "Enum":
		required = append(required, "name", "members")
		t.tag = text(m["name"])
		members, _ := m["members"].([]any)
		if !qualified.MatchString(t.tag) || len(members) == 0 {
			return typ{}, errors.New("invalid enum declaration")
		}
		for _, member := range members {
			s := text(member)
			if !identifier.MatchString(s) {
				return typ{}, errors.New("invalid enum member")
			}
			t.members = append(t.members, s)
		}
		slices.Sort(t.members)
		if len(slices.Compact(t.members)) != len(t.members) {
			return typ{}, errors.New("duplicate enum member")
		}
		if prev, ok := enums[t.tag]; ok && !slices.Equal(prev, t.members) {
			return typ{}, fmt.Errorf("conflicting definitions of %s", t.tag)
		}
		enums[t.tag] = t.members
	case "Record":
		required = append(required, "fields")
		fields, _ := m["fields"].(object)
		if len(fields) == 0 {
			return typ{}, errors.New("empty record")
		}
		t.fields = map[string]typ{}
		for _, k := range keys(fields) {
			if !identifier.MatchString(k) {
				return typ{}, fmt.Errorf("invalid field %q", k)
			}
			field, err := enums.parse(fields[k])
			if err != nil {
				return typ{}, fmt.Errorf("%s: %w", k, err)
			}
			t.fields[k] = field
		}
	default:
		return typ{}, fmt.Errorf("unsupported type %q", t.kind)
	}
	_, err := sconjson.Object(v, required...)
	return t, err
}

func (t typ) numeric() bool { return t.kind == "Money" || t.kind == "Decimal" || t.kind == "Integer" }

// join returns the smallest representable type admitting both branches.
// Requiring join(actual, required) == required also checks call boundaries.
func join(a, b typ) (typ, error) {
	if a.kind != b.kind || a.scale != b.scale || a.tag != b.tag || len(a.fields) != len(b.fields) {
		return typ{}, fmt.Errorf("incompatible types %s(%s,%d) and %s(%s,%d)", a.kind, a.tag, a.scale, b.kind, b.tag, b.scale)
	}
	out := a
	out.lo, out.hi = min(a.lo, b.lo), max(a.hi, b.hi)
	if a.kind == "Record" {
		out.fields = map[string]typ{}
		for _, k := range keys(a.fields) {
			t, err := join(a.fields[k], b.fields[k])
			if err != nil {
				return typ{}, fmt.Errorf("%s: %w", k, err)
			}
			out.fields[k] = t
		}
	}
	return out, nil
}

func (t typ) read(v any) (any, error) {
	switch t.kind {
	case "Boolean":
		if b, ok := v.(bool); ok {
			return b, nil
		}
	case "DateTime":
		if validTime(text(v)) {
			return v, nil
		}
	case "Enum":
		if slices.Contains(t.members, text(v)) {
			return v, nil
		}
	case "Record":
		m, err := sconjson.Object(v, keys(t.fields)...)
		if err != nil {
			return nil, err
		}
		out := object{}
		for _, k := range keys(t.fields) {
			out[k], err = t.fields[k].read(m[k])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", k, err)
			}
		}
		return out, nil
	default:
		if t.kind == "Money" {
			m, err := sconjson.Object(v, "currency", "amount")
			if err != nil || m["currency"] != t.tag {
				return nil, fmt.Errorf("expected Money in %s", t.tag)
			}
			v = m["amount"]
		}
		n, err := units(v, t.scale)
		if err != nil {
			return nil, err
		}
		if n < t.lo || n > t.hi {
			return nil, errDomain
		}
		return n, nil
	}
	return nil, fmt.Errorf("invalid %s value", t.kind)
}

func (t typ) wire(v any) any {
	switch t.kind {
	case "Record":
		out := object{}
		for k, f := range t.fields {
			out[k] = f.wire(v.(object)[k])
		}
		return out
	case "Money":
		return object{"currency": t.tag, "amount": format(v.(int64), t.scale)}
	case "Integer", "Decimal":
		return format(v.(int64), t.scale)
	default:
		return v
	}
}
