package conf

import (
	"fmt"
	"os"
	"regexp"
)

type (
	// Option defines the method to customize the config options.
	Option func(opt *options)

	options struct {
		env bool
	}
)

// UseEnv expands $NAME and ${NAME} references when loading configuration.
// Use $$ for a literal dollar. Referencing an unset variable returns an error.
func UseEnv() Option {
	return func(opt *options) {
		opt.env = true
	}
}

var envReference = regexp.MustCompile(`\$\$|\$\{[^{}]+\}|\$[a-zA-Z_][a-zA-Z0-9_]*`)

func expandEnv(content string) (string, error) {
	var err error
	expanded := envReference.ReplaceAllStringFunc(content, func(ref string) string {
		if ref == "$$" {
			return "$"
		}

		name := ref[1:]
		if ref[1] == '{' {
			name = ref[2 : len(ref)-1]
		}

		value, ok := os.LookupEnv(name)
		if !ok && err == nil {
			err = fmt.Errorf("environment variable %q is not set", name)
		}
		return value
	})
	return expanded, err
}
