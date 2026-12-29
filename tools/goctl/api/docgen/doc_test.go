package docgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/api/parser"
)

const testTypes = `syntax = "v1"

type Leaf {
	Value string
}

type Inner {
	Leaf Leaf
}

type Outer {
	Inner Inner
}

type Node {
	Children []*Node
}

type Containers {
	Slice   []Leaf
	Pointer *Inner
	Map     map[string][]Node
}

service demo-api {
	@handler demo
	get /demo returns (RESPONSE)
}
`

func TestGenDocResponseTypes(t *testing.T) {
	const (
		leaf  = "type Leaf struct {\n\tValue string \n}"
		inner = "type Inner struct {\n\tLeaf Leaf \n}"
		node  = "type Node struct {\n\tChildren []*Node \n}"
	)

	tests := []struct {
		name     string
		response string
		want     []string
	}{
		{name: "struct", response: "Leaf", want: []string{leaf}},
		{name: "pointer", response: "*Leaf", want: []string{leaf}},
		{name: "slice", response: "[]Leaf", want: []string{leaf}},
		{name: "slice of pointers", response: "[]*Leaf", want: []string{leaf}},
		{name: "slice of primitives", response: "[]string"},
		{name: "recursive", response: "Node", want: []string{node}},
		{name: "nested structs", response: "Outer", want: []string{"type Outer struct", inner, leaf}},
		{name: "containers", response: "Containers", want: []string{"type Containers struct", leaf, inner, node}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			apiFile := filepath.Join(dir, "demo.api")
			content := strings.Replace(testTypes, "RESPONSE", test.response, 1)
			require.NoError(t, os.WriteFile(apiFile, []byte(content), 0o644))

			api, err := parser.Parse(apiFile)
			require.NoError(t, err)
			require.NoError(t, genDoc(api, dir, "demo.md"))

			doc, err := os.ReadFile(filepath.Join(dir, "demo.md"))
			require.NoError(t, err)
			assert.Contains(t, string(doc), "- Response: `"+test.response+"`")
			last := -1
			for _, want := range test.want {
				pos := strings.Index(string(doc), want)
				assert.Greater(t, pos, last, "unexpected type order in:\n%s", doc)
				last = pos
				assert.Equal(t, 1, strings.Count(string(doc), want), "%s in:\n%s", want, doc)
			}
			assert.Equal(t, len(test.want), strings.Count(string(doc), "type "), "%s", doc)
		})
	}
}
