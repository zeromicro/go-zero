package gogen

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
)

func TestGoCommandDryRun(t *testing.T) {
	env.Set(t, env.GoctlExperimental, env.ExperimentalOn)
	root := t.TempDir()
	apiFile := filepath.Join(root, "demo.api")
	dir := filepath.Join(root, "service")
	const source = `type Reply {
    Message string
}
@server (
    group: demo
    middleware: TokenValidate
)
service demo-api {
    @handler Greet
    get /greet returns (Reply)
}
`
	require.NoError(t, os.WriteFile(apiFile, []byte(source), 0644))
	oldAPI, oldDir, oldStyle := VarStringAPI, VarStringDir, VarStringStyle
	oldDryRun, oldJSON, oldTest, oldGroup := VarBoolDryRun, VarBoolJSON, VarBoolWithTest, VarBoolTypeGroup
	t.Cleanup(func() {
		VarStringAPI, VarStringDir, VarStringStyle = oldAPI, oldDir, oldStyle
		VarBoolDryRun, VarBoolJSON, VarBoolWithTest, VarBoolTypeGroup = oldDryRun, oldJSON, oldTest, oldGroup
	})
	VarStringAPI, VarStringDir, VarStringStyle = apiFile, dir, "go_zero"
	VarBoolDryRun, VarBoolJSON, VarBoolWithTest, VarBoolTypeGroup = true, true, true, true

	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	require.NoError(t, GoCommand(cmd, nil))
	require.NoDirExists(t, dir)
	var plan preview
	require.NoError(t, json.Unmarshal(buf.Bytes(), &plan))
	require.NotEmpty(t, plan.Changes)
	for _, change := range plan.Changes {
		require.Equal(t, "create", change.Action)
	}
	require.Contains(t, plan.Changes, fileAction{"internal/logic/demo/greet_logic_test.go", "create"})
	require.Contains(t, plan.Changes, fileAction{"internal/middleware/tokenvalidate_middleware.go", "create"})

	for _, name := range []string{"internal/logic/demo/greet_logic.go", "internal/handler/routes.go", "internal/types/demo.go"} {
		file := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0755))
		require.NoError(t, os.WriteFile(file, []byte("existing"), 0644))
	}
	buf.Reset()
	VarBoolJSON = false
	require.NoError(t, GoCommand(cmd, nil))
	require.Contains(t, buf.String(), "preserve\tinternal/logic/demo/greet_logic.go\n")
	require.Contains(t, buf.String(), "overwrite\tinternal/handler/routes.go\n")
	require.Contains(t, buf.String(), "overwrite\tinternal/types/demo.go\n")
	require.NoFileExists(t, filepath.Join(dir, "go.mod"))
	require.NoDirExists(t, filepath.Join(dir, "etc"))
	data, err := os.ReadFile(filepath.Join(dir, "internal/handler/routes.go"))
	require.NoError(t, err)
	require.Equal(t, "existing", string(data))
	data, err = os.ReadFile(apiFile)
	require.NoError(t, err)
	require.Equal(t, source, string(data))

	VarBoolJSON, VarBoolDryRun = true, false
	require.ErrorContains(t, GoCommand(cmd, nil), "--json requires --dry-run")
}
