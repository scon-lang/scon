package scalar

import (
	"errors"
	"fmt"

	"github.com/scon-lang/scon/internal/sconjson"
)

func decode(data []byte) (any, error) {
	v, err := sconjson.Decode(data, false)
	if errors.Is(err, sconjson.ErrDepth) {
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	return v, err
}

func object(v any, keys ...string) (map[string]any, error) {
	return sconjson.Object(v, keys...)
}
