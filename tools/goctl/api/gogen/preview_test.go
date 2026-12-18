package gogen

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

const previewAPI = `type Reply {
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

func setupPreview(t *testing.T) (*cobra.Command, *bytes.Buffer) {
	t.Helper()
	env.Set(t, env.GoctlExperimental, env.ExperimentalOn)
	root := t.TempDir()
	apiFile := filepath.Join(root, "demo.api")
	dir := filepath.Join(root, "service")
	require.NoError(t, os.WriteFile(apiFile, []byte(previewAPI), 0644))
	oldTmp := tmpDir
	tmpDir = filepath.Join(root, "backups")
	oldAPI, oldDir, oldStyle := VarStringAPI, VarStringDir, VarStringStyle
	oldDryRun, oldJSON, oldTest, oldGroup := VarBoolDryRun, VarBoolJSON, VarBoolWithTest, VarBoolTypeGroup
	t.Cleanup(func() {
		tmpDir = oldTmp
		VarStringAPI, VarStringDir, VarStringStyle = oldAPI, oldDir, oldStyle
		VarBoolDryRun, VarBoolJSON, VarBoolWithTest, VarBoolTypeGroup = oldDryRun, oldJSON, oldTest, oldGroup
	})
	VarStringAPI, VarStringDir, VarStringStyle = apiFile, dir, "go_zero"
	VarBoolDryRun, VarBoolJSON, VarBoolWithTest, VarBoolTypeGroup = true, true, true, true

	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	return cmd, &buf
}

func TestGoCommandDryRun(t *testing.T) {
	cmd, buf := setupPreview(t)
	dir, apiFile := VarStringDir, VarStringAPI
	require.NoError(t, GoCommand(cmd, nil))
	require.NoDirExists(t, dir)
	var plan preview
	require.NoError(t, json.Unmarshal(buf.Bytes(), &plan))
	require.Len(t, plan.Changes, 13)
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
	require.Equal(t, previewAPI, string(data))
	require.NoDirExists(t, tmpDir)
}

func TestPreviewMatchesGeneration(t *testing.T) {
	cmd, buf := setupPreview(t)
	require.NoError(t, GoCommand(cmd, nil))
	var plan preview
	require.NoError(t, json.Unmarshal(buf.Bytes(), &plan))

	VarBoolDryRun, VarBoolJSON = false, false
	oldHome := VarStringHome
	VarStringHome = t.TempDir()
	t.Cleanup(func() {
		VarStringHome = oldHome
		pathx.RegisterGoctlHome(oldHome)
	})
	require.NoError(t, GoCommand(cmd, nil))
	var files []fileAction
	err := fs.WalkDir(os.DirFS(VarStringDir), ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && name != "go.mod" {
			files = append(files, fileAction{File: name, Action: "create"})
		}
		return err
	})
	require.NoError(t, err)
	require.Equal(t, files, plan.Changes)

	// Mark every file, then verify that a second generation only replaces
	// the ones identified by the preview.
	for _, file := range files {
		require.NoError(t, os.WriteFile(filepath.Join(VarStringDir, file.File), []byte("edited"), 0644))
	}
	buf.Reset()
	VarBoolDryRun, VarBoolJSON = true, true
	require.NoError(t, GoCommand(cmd, nil))
	require.NoError(t, json.Unmarshal(buf.Bytes(), &plan))
	require.Len(t, plan.Changes, len(files))
	for _, file := range files {
		content, err := os.ReadFile(filepath.Join(VarStringDir, file.File))
		require.NoError(t, err)
		require.Equal(t, "edited", string(content), file.File)
	}
	VarBoolDryRun, VarBoolJSON = false, false
	require.NoError(t, GoCommand(cmd, nil))
	for i, change := range plan.Changes {
		require.Equal(t, files[i].File, change.File)
		content, err := os.ReadFile(filepath.Join(VarStringDir, change.File))
		require.NoError(t, err)
		if string(content) == "edited" {
			require.Equal(t, "preserve", change.Action, change.File)
		} else {
			require.Equal(t, "overwrite", change.Action, change.File)
		}
	}
}

func TestPreviewConflicts(t *testing.T) {
	cmd, buf := setupPreview(t)
	require.NoError(t, GoCommand(cmd, nil))
	var plan preview
	require.NoError(t, json.Unmarshal(buf.Bytes(), &plan))
	// Every generation step must propagate conflicts without printing a partial plan.
	for _, change := range plan.Changes {
		t.Run(change.File, func(t *testing.T) {
			VarStringDir = t.TempDir()
			conflict := filepath.Join(VarStringDir, change.File)
			require.NoError(t, os.MkdirAll(conflict, 0755))
			buf.Reset()
			require.ErrorContains(t, GoCommand(cmd, nil), change.File+" is a directory")
			require.Empty(t, buf.String())
			require.DirExists(t, conflict)
			require.NoDirExists(t, tmpDir)
		})
	}
}

func TestPreviewErrors(t *testing.T) {
	tests := []struct {
		name  string
		setup func()
		want  string
	}{
		{"missing api", func() { VarStringAPI = "" }, "missing -api"},
		{"missing dir", func() { VarStringDir = "" }, "missing -dir"},
		{"json without dry run", func() { VarBoolDryRun = false }, "--json requires --dry-run"},
		{"empty style", func() { VarStringStyle = " " }, "missing namingFormat"},
		{"invalid style", func() { VarStringStyle = "invalid" }, "unsupported format"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, buf := setupPreview(t)
			dir := VarStringDir
			tt.setup()
			require.ErrorContains(t, GoCommand(cmd, nil), tt.want)
			require.Empty(t, buf.String())
			require.NoDirExists(t, dir)
		})
	}
}

func TestPreviewInvalidAPI(t *testing.T) {
	cmd, buf := setupPreview(t)
	for _, source := range []string{"service {", "type Reply {}"} {
		require.NoError(t, os.WriteFile(VarStringAPI, []byte(source), 0644))
		require.Error(t, GoCommand(cmd, nil))
		require.Empty(t, buf.String())
		require.NoDirExists(t, VarStringDir)
	}
}

func TestPreviewIOErrors(t *testing.T) {
	var plan preview
	var pathErr *os.PathError
	require.ErrorAs(t, plan.record(t.TempDir(), fileGenConfig{filename: "bad\x00name"}), &pathErr)
	require.Empty(t, plan.Changes)

	plan.Changes = []fileAction{{File: "a.go", Action: "create"}}
	reader, writer := io.Pipe()
	require.NoError(t, reader.Close())
	for _, asJSON := range []bool{true, false} {
		require.ErrorIs(t, plan.write(writer, asJSON), io.ErrClosedPipe)
	}
}

func TestPreviewSkipsTemplateLoading(t *testing.T) {
	for _, name := range []string{etcTemplateFile, routesAdditionTemplateFile} {
		t.Run(name, func(t *testing.T) {
			cmd, _ := setupPreview(t)
			home := t.TempDir()
			pathx.RegisterGoctlHome(home)
			t.Cleanup(func() { pathx.RegisterGoctlHome(VarStringHome) })
			// A directory in place of a template makes reading it fail on every OS.
			require.NoError(t, os.MkdirAll(filepath.Join(home, category, name), 0755))
			require.NoError(t, GoCommand(cmd, nil))
			require.NoDirExists(t, VarStringDir)
			VarBoolDryRun, VarBoolJSON = false, false
			require.ErrorContains(t, GoCommand(cmd, nil), name)
		})
	}
}

func TestGenerationInvalidDestination(t *testing.T) {
	t.Run("regular file", func(t *testing.T) {
		cmd, _ := setupPreview(t)
		require.NoError(t, os.WriteFile(VarStringDir, []byte("existing"), 0644))
		VarBoolDryRun, VarBoolJSON = false, false
		require.Error(t, GoCommand(cmd, nil))
		data, err := os.ReadFile(VarStringDir)
		require.NoError(t, err)
		require.Equal(t, "existing", string(data))
	})
	t.Run("dangling symlink", func(t *testing.T) {
		cmd, _ := setupPreview(t)
		target := filepath.Join(t.TempDir(), "missing")
		if err := os.Symlink(target, VarStringDir); err != nil {
			t.Skipf("cannot create symlink: %v", err)
		}
		VarBoolDryRun, VarBoolJSON = false, false
		require.Error(t, GoCommand(cmd, nil))
		require.NoDirExists(t, target)
	})
}
