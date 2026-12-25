// Package migrate upgrades a closed graph of legacy BCS contracts offline.
package migrate

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/scon-lang/scon/internal/scalar"
	"github.com/scon-lang/scon/internal/sconjson"
	"github.com/scon-lang/scon/internal/typed"
)

func digest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// Convert returns validated SCON documents in input order, root first.
// Imports are resolved by their original byte digests before being re-pinned.
func Convert(files [][]byte) ([][]byte, error) {
	if len(files) == 0 || len(files) > typed.MaxContracts {
		return nil, errors.New("invalid contract count")
	}
	index := make(map[string]int)
	for i, raw := range files {
		if len(raw) > typed.MaxBytes {
			return nil, errors.New("contract exceeds byte limit")
		}
		hash := digest(raw)
		if _, ok := index[hash]; ok {
			return nil, errors.New("duplicate artifact")
		}
		index[hash] = i
	}

	out := make([][]byte, len(files))
	visiting := make([]bool, len(files))
	var draft string
	var convert func(int) error
	convert = func(i int) error {
		if out[i] != nil {
			return nil
		}
		if visiting[i] {
			return errors.New("cyclic imports")
		}
		visiting[i] = true
		value, err := sconjson.Decode(files[i], true)
		if err != nil {
			return err
		}
		doc, _ := value.(map[string]any)
		legacy, _ := doc["specification"].(string)
		switch legacy {
		case "bcs/draft-1":
			doc["specification"] = scalar.Specification
		case "bcs/draft-2":
			doc["specification"] = typed.Specification
		case "bcs/draft-3":
			doc["specification"] = typed.GuaranteedSpecification
		default:
			return errors.New("expected a legacy BCS draft 1, 2 or 3")
		}
		if i == 0 {
			draft = legacy
		} else if legacy != draft {
			return errors.New("mixed specification versions")
		}
		imports, _ := doc["imports"].(map[string]any)
		for alias, v := range imports {
			pin, err := sconjson.Object(v, "rule", "revision", "sha256")
			if err != nil {
				return err
			}
			hash, _ := pin["sha256"].(string)
			child, ok := index[hash]
			if !ok {
				return fmt.Errorf("missing or changed dependency %q", alias)
			}
			if err := convert(child); err != nil {
				return fmt.Errorf("import %s: %w", alias, err)
			}
			pin["sha256"] = digest(out[child])
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			return err
		}
		out[i] = append(raw, '\n')
		visiting[i] = false
		return nil
	}
	if err := convert(0); err != nil {
		return nil, err
	}
	for _, data := range out {
		if data == nil {
			return nil, errors.New("unreferenced contract supplied")
		}
	}
	// Check identities, all expressions, examples and output byte limits.
	if draft == "bcs/draft-1" {
		if _, err := scalar.Load(out[0]); err != nil {
			return nil, err
		}
	} else if _, err := typed.Load(out[0], out[1:]...); err != nil {
		return nil, err
	}
	return out, nil
}
