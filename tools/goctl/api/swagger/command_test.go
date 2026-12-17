package swagger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v2"
)

const testXDateAPI = `syntax = "v1"

type PingReq {
	Name string ` + "`json:\"name\"`" + `
}

service demo {
	@handler ping
	get /ping (PingReq)
}
`

func TestCommandXDate(t *testing.T) {
	dir := t.TempDir()
	apiFile := filepath.Join(dir, "demo.api")
	require.NoError(t, os.WriteFile(apiFile, []byte(testXDateAPI), 0644))

	tests := []struct {
		name    string
		yaml    bool
		noXDate bool
		want    bool
	}{
		{name: "json default", want: true},
		{name: "json no-x-date", noXDate: true, want: false},
		{name: "yaml default", yaml: true, want: true},
		{name: "yaml no-x-date", yaml: true, noXDate: true, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setCommandVars(t, apiFile, t.TempDir(), tt.yaml, tt.noXDate)
			require.NoError(t, Command(nil, nil))

			var (
				doc  map[string]any
				file string
			)
			if tt.yaml {
				file = filepath.Join(VarStringDir, "demo.yaml")
				data, err := os.ReadFile(file)
				require.NoError(t, err)
				var raw map[any]any
				require.NoError(t, yaml.Unmarshal(data, &raw))
				doc = make(map[string]any, len(raw))
				for k, v := range raw {
					doc[k.(string)] = v
				}
			} else {
				file = filepath.Join(VarStringDir, "demo.json")
				data, err := os.ReadFile(file)
				require.NoError(t, err)
				require.NoError(t, json.Unmarshal(data, &doc))
			}

			_, ok := doc["x-date"]
			assert.Equal(t, tt.want, ok)
			// the other generated extensions are kept either way
			assert.Contains(t, doc, "x-goctl-version")
		})
	}
}

func setCommandVars(t *testing.T, api, dir string, useYaml, noXDate bool) {
	t.Helper()

	oldAPI, oldDir, oldFilename := VarStringAPI, VarStringDir, VarStringFilename
	oldYaml, oldNoXDate := VarBoolYaml, VarBoolNoXDate
	t.Cleanup(func() {
		VarStringAPI, VarStringDir, VarStringFilename = oldAPI, oldDir, oldFilename
		VarBoolYaml, VarBoolNoXDate = oldYaml, oldNoXDate
	})

	VarStringAPI = api
	VarStringDir = dir
	VarStringFilename = ""
	VarBoolYaml = useYaml
	VarBoolNoXDate = noXDate
}
