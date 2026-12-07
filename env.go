package proxy

import (
	"fmt"
	"os"
	"regexp"
)

var envRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expandInputs returns a copy of inputs where every ${NAME} inside a string, at any depth, is
// replaced by the value of environment variable NAME. It fails if a referenced variable is unset
// or empty.
func expandInputs(inputs map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(inputs))
	for k, v := range inputs {
		x, err := expandEnv(v)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		out[k] = x
	}
	return out, nil
}

func expandEnv(v any) (any, error) {
	switch v := v.(type) {
	case string:
		return expandString(v)
	case map[string]any:
		return expandInputs(v)
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			x, err := expandEnv(e)
			if err != nil {
				return nil, fmt.Errorf("%d: %w", i, err)
			}
			out[i] = x
		}
		return out, nil
	default:
		return v, nil
	}
}

func expandString(s string) (string, error) {
	var err error
	out := envRef.ReplaceAllStringFunc(s, func(ref string) string {
		name := envRef.FindStringSubmatch(ref)[1]
		val := os.Getenv(name)
		if val == "" && err == nil {
			err = fmt.Errorf("environment variable %s is unset or empty", name)
		}
		return val
	})
	return out, err
}
