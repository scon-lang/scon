// Package emit binds language backends to the same validated SCON and IR bytes.
package emit

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/scon-lang/scon/internal/stackir"
	"github.com/scon-lang/scon/internal/typed"
)

type Artifact struct {
	Generator  string `json:"generator"`
	Digest     string `json:"contract_sha256"`
	IRHash     string `json:"ir_sha256"`
	SourceHash string `json:"source_sha256"`
	Source     string `json:"source"`
}

func Digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

type Renderer func(typed.Summary, stackir.Program, string) ([]byte, error)

// Generate accepts a fresh compilation (nil) or an exact decoded match. A
// well-typed stack alone is insufficient: the emitter relies on the original
// contract's range analysis and on the compiler's discount instruction shape.
func Generate(c *typed.Contract, ir []byte, generator string, render Renderer) (Artifact, error) {
	canonical, err := stackir.Compile(c)
	if err != nil {
		return Artifact{}, fmt.Errorf("UNSUPPORTED: %w", err)
	}
	if ir == nil {
		ir = canonical
	} else if err := stackir.Validate(c, ir); err != nil {
		return Artifact{}, fmt.Errorf("INVALID_IR: %w", err)
	}
	var program stackir.Program
	if err := json.Unmarshal(ir, &program); err != nil {
		return Artifact{}, err
	}
	if !bytes.Equal(ir, canonical) {
		var expected stackir.Program
		if err := json.Unmarshal(canonical, &expected); err != nil {
			return Artifact{}, err
		}
		if !reflect.DeepEqual(program, expected) {
			return Artifact{}, errors.New("IR_MISMATCH: generation requires the reference instruction sequence and ordered checks")
		}
	}
	hash := Digest(ir)
	source, err := render(c.Summary(), program, hash)
	if err != nil {
		return Artifact{}, err
	}
	return Artifact{generator, program.Digest, hash, Digest(source), string(source)}, nil
}

func Units(s string) (int64, error) {
	return strconv.ParseInt(strings.ReplaceAll(s, ".", ""), 10, 64)
}

// Discount recognizes the only wide product emitted by the scalar compiler.
// Keep the repeated price as a single expression in every target.
func Discount(code []string) (numerator, denominator string, err error) {
	if len(code) < 6 || code[0] != "dup" || code[2] != "mul" || code[4] != "div" || code[5] != "sub" {
		return "", "", errors.New("unsupported discount sequence")
	}
	r, rOK := strings.CutPrefix(code[1], "push:")
	d, dOK := strings.CutPrefix(code[3], "push:")
	rate, errR := strconv.ParseUint(r, 10, 63)
	den, errD := strconv.ParseUint(d, 10, 63)
	if !rOK || !dOK || errR != nil || errD != nil || den == 0 || rate > den || den > 1_000_000_000 {
		return "", "", errors.New("unsupported discount rate")
	}
	return r, d, nil
}
