package conf

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExpandConfigEnvCommentSyntax(t *testing.T) {
	t.Setenv("GO_ZERO_CONF_ENV", "value\nsecond line")
	const ref = "$GO_ZERO_CONF_ENV"
	tests := []struct {
		name, extension, input, expected string
	}{
		{"json5 line", ".json5", "// " + ref + "\r\n{x: 'abc'}", "// " + ref + "\r\n{x: 'abc'}"},
		{"json5 block", ".json5", "/* " + ref + " */ {x: '/* " + ref + " */'}", "/* " + ref + " */ {x: '/* value\nsecond line */'}"},
		{"toml multiline", ".toml", "x = '''\n# " + ref + "''' # " + ref, "x = '''\n# value\nsecond line''' # " + ref},
		{"yaml plain scalar", ".yaml", "x: it's a URL#" + ref + " # " + ref, "x: it's a URL#value\nsecond line # " + ref},
		{"yaml header and block", ".yaml", "x: |2 # " + ref + "\n  # " + ref + "\n# " + ref, "x: |2 # " + ref + "\n  # value\nsecond line\n# " + ref},
		{"yaml document indicator", ".yaml", "--- |2\n  # " + ref, "--- |2\n  # value\nsecond line"},
		{"yaml quoted and flow", ".yml", "x: ['it''s # " + ref + "'] # " + ref, "x: ['it''s # value\nsecond line'] # " + ref},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := expandConfigEnv(test.input, test.extension)
			require.NoError(t, err)
			require.Equal(t, test.expected, got)
		})
	}
}
