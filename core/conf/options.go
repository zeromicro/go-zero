package conf

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type (
	// Option defines the method to customize the config options.
	Option func(opt *options)

	options struct {
		env bool
	}
)

// UseEnv expands $NAME and ${NAME} references when loading configuration.
// Use $$ for a literal dollar. Unset references return an error unless they
// only appear in configuration comments.
func UseEnv() Option {
	return func(opt *options) {
		opt.env = true
	}
}

var envReference = regexp.MustCompile(`\$\$|\$\{[^{}]+\}|\$[a-zA-Z_][a-zA-Z0-9_]*`)

func expandEnv(content string) (string, error) {
	var err error
	expanded := replaceEnv(content, func(name string) string {
		if err == nil {
			err = unsetEnvError(name)
		}
		return ""
	})
	return expanded, err
}

// expandConfigEnv uses the format parser to distinguish unresolved references
// in comments from references that affect the parsed configuration.
func expandConfigEnv(content []byte, convert func([]byte) ([]byte, error)) ([]byte, error) {
	expanded, err := expandEnv(string(content))
	if convert == nil {
		return []byte(expanded), err
	}
	if err == nil {
		return convert([]byte(expanded))
	}

	// Numeric markers are accepted both inside strings and as bare values by
	// the config formats. The converted document excludes comment text.
	type missingReference struct {
		name, marker string
	}

	plainJSON, plainErr := convert([]byte(expanded))
	var unresolved []missingReference
	// Keep markers large enough to avoid common values and within JSON5's
	// exactly representable integer range.
	markerID := int64(1 << 49)
	marked := replaceEnv(string(content), func(name string) string {
		for {
			markerID++
			marker := strconv.FormatInt(markerID, 10)
			if !strings.Contains(expanded, marker) && !bytes.Contains(plainJSON, []byte(marker)) {
				unresolved = append(unresolved, missingReference{name, marker})
				return marker
			}
		}
	})

	markedJSON, parseErr := convert([]byte(marked))
	if parseErr != nil {
		return nil, err
	}

	if plainErr == nil && bytes.Equal(plainJSON, markedJSON) {
		return plainJSON, nil
	}

	for _, ref := range unresolved {
		if bytes.Contains(markedJSON, []byte(ref.marker)) {
			return nil, unsetEnvError(ref.name)
		}
	}
	return nil, err
}

func replaceEnv(content string, onMissing func(string) string) string {
	return envReference.ReplaceAllStringFunc(content, func(ref string) string {
		if ref == "$$" {
			return "$"
		}

		name := ref[1:]
		if ref[1] == '{' {
			name = ref[2 : len(ref)-1]
		}

		value, ok := os.LookupEnv(name)
		if !ok {
			return onMissing(name)
		}
		return value
	})
}

func unsetEnvError(name string) error {
	return fmt.Errorf("environment variable %q is not set", name)
}
