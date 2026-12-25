// Package sconjson decodes the common SCON wire format without losing duplicate keys.
package sconjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

var ErrDepth = errors.New("nesting exceeds 64")

// Decode reads tokens before binding fields. Default struct decoding accepts case
// aliases and silently overwrites duplicate keys, including escaped aliases.
func Decode(data []byte, allowBool bool) (any, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("invalid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	v, err := readValue(d, 0, allowBool)
	if err != nil {
		return nil, err
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, errors.New("trailing JSON data")
	}
	return v, nil
}

func readValue(d *json.Decoder, depth int, allowBool bool) (any, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	if s, ok := t.(string); ok {
		if strings.ContainsRune(s, utf8.RuneError) {
			return nil, errors.New("invalid Unicode or replacement character")
		}
		return s, nil
	}
	if b, ok := t.(bool); allowBool && ok {
		return b, nil
	}
	if depth >= 64 {
		return nil, ErrDepth
	}
	switch t {
	case json.Delim('{'):
		m := map[string]any{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return nil, err
			}
			k, ok := key.(string)
			if !ok || strings.ContainsRune(k, utf8.RuneError) {
				return nil, errors.New("invalid key")
			}
			if _, ok := m[k]; ok {
				return nil, fmt.Errorf("duplicate field %q", k)
			}
			m[k], err = readValue(d, depth+1, allowBool)
			if err != nil {
				return nil, err
			}
		}
		_, err = d.Token()
		return m, err
	case json.Delim('['):
		var list []any
		for d.More() {
			v, err := readValue(d, depth+1, allowBool)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		_, err = d.Token()
		return list, err
	default:
		if allowBool {
			return nil, errors.New("expected a string, boolean, array or object")
		}
		return nil, errors.New("SCON values must be strings, arrays or objects")
	}
}

func Object(v any, keys ...string) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("expected object")
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return nil, fmt.Errorf("missing %q", k)
		}
	}
	if len(m) != len(keys) {
		return nil, errors.New("unexpected field")
	}
	return m, nil
}
