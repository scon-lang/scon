// Package core implements the SCON 0.1 native source frontend, typed Core IR,
// canonical identity hashing, exact step/observation evaluation and finite
// verification with zero JSON or external dependencies.
package core

import (
	"bytes"
	"fmt"
	"unicode/utf8"
)

// Span records a 1-based line and column position in native source.
type Span struct {
	Line int
	Col  int
}

// Diagnostic reports a lexical, syntax, static or unsupported-version error
// without embedding machine-specific paths.
type Diagnostic struct {
	Span    Span
	Rule    string
	Owner   string
	Message string
}

func (d *Diagnostic) Error() string {
	loc := ""
	if d.Span.Line > 0 {
		loc = fmt.Sprintf("%d:%d: ", d.Span.Line, d.Span.Col)
	}
	if d.Owner != "" {
		return fmt.Sprintf("%s%s (%s): %s", loc, d.Rule, d.Owner, d.Message)
	}
	return fmt.Sprintf("%s%s: %s", loc, d.Rule, d.Message)
}

func diag(span Span, rule, owner, format string, args ...any) error {
	return &Diagnostic{
		Span:    span,
		Rule:    rule,
		Owner:   owner,
		Message: fmt.Sprintf(format, args...),
	}
}

// tokenKind identifies lexical tokens for SCON 0.1.
type tokenKind string

const (
	tokEOF     tokenKind = "EOF"
	tokNL      tokenKind = "NL"
	tokName    tokenKind = "NAME"
	tokInt     tokenKind = "INT"
	tokVersion tokenKind = "VERSION"
)

var keywords = map[string]bool{
	"Bool": true, "Int": true, "and": true, "assume": true, "changes": true,
	"div_floor": true, "else": true, "ensures": true, "enum": true, "false": true,
	"feature": true, "if": true, "invariant": true, "next": true, "not": true,
	"or": true, "post": true, "pre": true, "record": true, "relation": true,
	"requires": true, "result": true, "rule": true, "scon": true, "state": true,
	"step": true, "system": true, "then": true, "true": true, "unchanged": true,
}

var operandEndKinds = map[tokenKind]bool{
	tokName: true, tokInt: true, "true": true, "false": true,
	"result": true, ")": true, "}": true,
}

var multiOps = []string{"<=>", "=>", "==", "!=", "<=", ">=", "..", "->"}

type token struct {
	kind tokenKind
	text string
	span Span
}

func isASCIIAlpha(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

func isASCIIDigit(b byte) bool {
	return '0' <= b && b <= '9'
}

func isASCIIIdentCont(b byte) bool {
	return isASCIIAlpha(b) || isASCIIDigit(b) || b == '_'
}

func isSingleOp(b byte) bool {
	switch b {
	case '<', '>', '+', '-', '*', ':', '=', ',', '.', '(', ')', '[', ']', '{', '}':
		return true
	default:
		return false
	}
}

func tokenize(raw []byte) ([]token, error) {
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		return nil, diag(Span{1, 1}, "LEX_ERROR", "", "UTF-8 BOM is rejected")
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return nil, diag(Span{1, 1}, "LEX_ERROR", "", "NUL byte is rejected")
	}
	if !utf8.Valid(raw) {
		return nil, diag(Span{1, 1}, "LEX_ERROR", "", "invalid UTF-8")
	}

	s := string(raw)
	n := len(s)
	i := 0
	line := 1
	col := 1
	var prevSig tokenKind
	var tokens []token

	for i < n {
		if len(tokens) > maxTokens {
			return nil, diag(Span{line, col}, "UNSUPPORTED", "", "token budget exceeded")
		}
		b := s[i]
		if b == ' ' || b == '\t' {
			i++
			col++
			continue
		}
		if b == '\r' {
			if i+1 < n && s[i+1] == '\n' {
				tokens = append(tokens, token{kind: tokNL, text: "\n", span: Span{line, col}})
				i += 2
				line++
				col = 1
				continue
			}
			return nil, diag(Span{line, col}, "LEX_ERROR", "", "lone carriage return is rejected")
		}
		if b == '\n' {
			tokens = append(tokens, token{kind: tokNL, text: "\n", span: Span{line, col}})
			i++
			line++
			col = 1
			continue
		}
		if b == '/' && i+1 < n && s[i+1] == '/' {
			i += 2
			col += 2
			for i < n && s[i] != '\n' && s[i] != '\r' {
				_, w := utf8.DecodeRuneInString(s[i:])
				i += w
				col++
			}
			continue
		}

		// Context-sensitive minus and signed integer literals.
		if b == '-' {
			if i+1 < n && s[i+1] == '>' {
				tokens = append(tokens, token{kind: "->", text: "->", span: Span{line, col}})
				prevSig = "->"
				i += 2
				col += 2
				continue
			}
			if operandEndKinds[prevSig] {
				tokens = append(tokens, token{kind: "-", text: "-", span: Span{line, col}})
				prevSig = "-"
				i++
				col++
				continue
			}
			if i+1 < n && s[i+1] == '0' {
				return nil, diag(Span{line, col}, "LEX_ERROR", "", "negative zero is rejected")
			}
			if i+1 < n && '1' <= s[i+1] && s[i+1] <= '9' {
				start, startCol := i, col
				i += 2
				col += 2
				for i < n && isASCIIDigit(s[i]) {
					i++
					col++
				}
				lit := s[start:i]
				tokens = append(tokens, token{kind: tokInt, text: lit, span: Span{line, startCol}})
				prevSig = tokInt
				continue
			}
			return nil, diag(Span{line, col}, "LEX_ERROR", "", "unary minus is not allowed")
		}

		// Non-negative integer literal or version token (e.g. 0.1 after "scon").
		if isASCIIDigit(b) {
			start, startCol := i, col
			if prevSig == "scon" {
				j := i
				for j < n && isASCIIDigit(s[j]) {
					j++
				}
				if j < n && s[j] == '.' && j+1 < n && isASCIIDigit(s[j+1]) {
					j++
					for j < n && isASCIIDigit(s[j]) {
						j++
					}
					ver := s[start:j]
					tokens = append(tokens, token{kind: tokVersion, text: ver, span: Span{line, startCol}})
					prevSig = tokVersion
					col += j - i
					i = j
					continue
				}
			}
			for i < n && isASCIIDigit(s[i]) {
				i++
				col++
			}
			lit := s[start:i]
			if len(lit) > 1 && lit[0] == '0' {
				return nil, diag(Span{line, startCol}, "LEX_ERROR", "", "leading zero in integer literal")
			}
			tokens = append(tokens, token{kind: tokInt, text: lit, span: Span{line, startCol}})
			prevSig = tokInt
			continue
		}

		// Identifiers and reserved words.
		if isASCIIAlpha(b) {
			start, startCol := i, col
			i++
			col++
			for i < n && isASCIIIdentCont(s[i]) {
				i++
				col++
			}
			word := s[start:i]
			kind := tokName
			if keywords[word] {
				kind = tokenKind(word)
			}
			tokens = append(tokens, token{kind: kind, text: word, span: Span{line, startCol}})
			prevSig = kind
			continue
		}

		// Multi-character operators (longest match).
		matched := ""
		for _, op := range multiOps {
			if len(s)-i >= len(op) && s[i:i+len(op)] == op {
				matched = op
				break
			}
		}
		if matched != "" {
			kind := tokenKind(matched)
			tokens = append(tokens, token{kind: kind, text: matched, span: Span{line, col}})
			prevSig = kind
			i += len(matched)
			col += len(matched)
			continue
		}

		if isSingleOp(b) {
			op := string(b)
			kind := tokenKind(op)
			tokens = append(tokens, token{kind: kind, text: op, span: Span{line, col}})
			prevSig = kind
			i++
			col++
			continue
		}

		r, _ := utf8.DecodeRuneInString(s[i:])
		return nil, diag(Span{line, col}, "LEX_ERROR", "", "unexpected character %q", r)
	}

	if len(tokens) > maxTokens {
		return nil, diag(Span{line, col}, "UNSUPPORTED", "", "token budget exceeded")
	}
	tokens = append(tokens, token{kind: tokEOF, text: "", span: Span{line, col}})
	return tokens, nil
}
