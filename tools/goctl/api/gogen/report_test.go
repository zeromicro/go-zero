package gogen

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/internal/genreport"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

const reportAPI = `type Reply {
 Value string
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

func setupReport(t *testing.T) {
	t.Helper()
	env.Set(t, env.GoctlExperimental, env.ExperimentalOn)
	api, dir, home, style := VarStringAPI, VarStringDir, VarStringHome, VarStringStyle
	tests, group, backup := VarBoolWithTest, VarBoolTypeGroup, tmpDir
	t.Cleanup(func() {
		VarStringAPI, VarStringDir, VarStringHome, VarStringStyle = api, dir, home, style
		VarBoolWithTest, VarBoolTypeGroup, tmpDir = tests, group, backup
		pathx.RegisterGoctlHome(home)
	})
	root := t.TempDir()
	VarStringAPI = filepath.Join(root, "demo.api")
	VarStringDir = filepath.Join(root, "service")
	VarStringHome = filepath.Join(root, "templates")
	tmpDir = filepath.Join(root, "backups")
	VarStringStyle = "go_zero"
	VarBoolWithTest, VarBoolTypeGroup = true, true
	require.NoError(t, os.WriteFile(VarStringAPI, []byte(reportAPI), 0644))
}

func runReport(t *testing.T) genreport.Report {
	t.Helper()
	cmd := &cobra.Command{}
	cmd.Flags().Bool("json", true, "")
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	err := GoCommand(cmd, nil)
	var r genreport.Report
	require.NoError(t, json.Unmarshal(buf.Bytes(), &r))
	require.Equal(t, err == nil, r.Success)
	if err != nil {
		require.Equal(t, err.Error(), r.Error)
	}
	for _, paths := range [][]string{r.Created, r.Regenerated, r.Preserved} {
		require.NotNil(t, paths)
		require.True(t, slices.IsSorted(paths))
	}
	return r
}

func TestGenerationReport(t *testing.T) {
	setupReport(t)
	first := runReport(t)
	require.True(t, first.Success, first.Error)
	require.Empty(t, first.Regenerated)
	require.Empty(t, first.Preserved)
	var files []string
	err := fs.WalkDir(os.DirFS(VarStringDir), ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && name != "go.mod" {
			files = append(files, name)
		}
		return err
	})
	require.NoError(t, err)
	require.Equal(t, files, first.Created)
	require.Len(t, files, 13)
	for _, name := range files {
		require.NoError(t, os.WriteFile(filepath.Join(VarStringDir, name), []byte("edited"), 0644))
	}
	updated := strings.Replace(reportAPI, " @handler Greet", " @handler List\n get /list returns (Reply)\n @handler Greet", 1)
	require.NoError(t, os.WriteFile(VarStringAPI, []byte(updated), 0644))
	next := runReport(t)
	require.True(t, next.Success, next.Error)
	require.Equal(t, []string{
		"internal/handler/demo/list_handler.go",
		"internal/handler/demo/list_handler_test.go",
		"internal/logic/demo/list_logic.go",
		"internal/logic/demo/list_logic_test.go",
	}, next.Created)
	require.Equal(t, []string{"internal/handler/routes.go", "internal/types/demo.go"}, next.Regenerated)
	var preserved []string
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(VarStringDir, name))
		require.NoError(t, err)
		if string(data) == "edited" {
			preserved = append(preserved, name)
		}
	}
	require.Len(t, preserved, len(files)-2)
	require.Equal(t, preserved, next.Preserved)
	again := runReport(t)
	require.True(t, again.Success, again.Error)
	require.Empty(t, again.Created)
	require.Equal(t, next.Regenerated, again.Regenerated)
	require.ElementsMatch(t, append(next.Preserved, next.Created...), again.Preserved)

	// A text-mode invocation must not inherit a prior report.
	require.NoError(t, GoCommand(&cobra.Command{}, nil))
}

func TestGenerationReportPartialFailure(t *testing.T) {
	setupReport(t)
	first := runReport(t)
	require.True(t, first.Success, first.Error)
	for _, name := range first.Created {
		t.Run(name, func(t *testing.T) {
			VarStringDir = filepath.Join(t.TempDir(), "service")
			conflict := filepath.Join(VarStringDir, name)
			require.NoError(t, os.MkdirAll(conflict, 0755))
			r := runReport(t)
			require.False(t, r.Success)
			require.Contains(t, r.Error, "is a directory")
			require.DirExists(t, conflict)
			require.NotContains(t, r.Created, name)
			require.Empty(t, r.Preserved)
			require.Empty(t, r.Regenerated)
			for _, file := range r.Created {
				require.FileExists(t, filepath.Join(VarStringDir, file))
			}
			if name == "internal/config/config.go" {
				require.Equal(t, []string{"etc/demo-api.yaml"}, r.Created)
			}
		})
	}
}

func TestGenerationReportErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T)
	}{
		{"missing api", func(t *testing.T) { VarStringAPI = "" }},
		{"missing dir", func(t *testing.T) { VarStringDir = "" }},
		{"missing file", func(t *testing.T) { VarStringAPI += ".missing" }},
		{"legacy missing file", func(t *testing.T) { env.Set(t, env.GoctlExperimental, env.ExperimentalOff); VarStringAPI += ".missing" }},
		{"invalid style", func(t *testing.T) { VarStringStyle = " " }},
		{"missing service", func(t *testing.T) { require.NoError(t, os.WriteFile(VarStringAPI, []byte("type Foo {}"), 0644)) }},
		{"wrong directory", func(t *testing.T) { VarStringDir = VarStringAPI }},
		{"invalid module", func(t *testing.T) {
			require.NoError(t, os.MkdirAll(VarStringDir, 0755))
			require.NoError(t, os.WriteFile(filepath.Join(VarStringDir, "go.mod"), []byte("invalid directive"), 0644))
		}},
		{"unreadable template", func(t *testing.T) {
			require.NoError(t, os.MkdirAll(filepath.Join(VarStringHome, category, etcTemplateFile), 0755))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupReport(t)
			tc.setup(t)
			r := runReport(t)
			require.False(t, r.Success)
			require.NotEmpty(t, r.Error)
			require.Empty(t, r.Created)
			require.Empty(t, r.Regenerated)
			require.Empty(t, r.Preserved)
		})
	}
}

func TestGenerationReportTemplateError(t *testing.T) {
	for _, name := range []string{routesTemplateFile, routesAdditionTemplateFile} {
		t.Run(name, func(t *testing.T) {
			setupReport(t)
			templateDir := filepath.Join(VarStringHome, category)
			require.NoError(t, os.MkdirAll(templateDir, 0755))
			require.NoError(t, os.WriteFile(filepath.Join(templateDir, name), []byte("{{"), 0644))
			route := "internal/handler/routes.go"
			filename := filepath.Join(VarStringDir, route)
			require.NoError(t, os.MkdirAll(filepath.Dir(filename), 0755))
			require.NoError(t, os.WriteFile(filename, []byte("existing"), 0644))
			r := runReport(t)
			require.False(t, r.Success)
			require.Contains(t, r.Error, "template")
			require.NotContains(t, r.Regenerated, route)
			data, err := os.ReadFile(filename)
			require.NoError(t, err)
			require.Equal(t, "existing", string(data))
		})
	}
}

func TestGenerationReportOutputError(t *testing.T) {
	setupReport(t)
	VarStringAPI = ""
	cmd := &cobra.Command{}
	cmd.Flags().Bool("json", true, "")
	reader, writer := io.Pipe()
	require.NoError(t, reader.Close())
	cmd.SetOut(writer)
	require.ErrorIs(t, GoCommand(cmd, nil), io.ErrClosedPipe)
}

func TestGenerationReportRemote(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	setupReport(t)
	// Keep both the template repository and goctl's clone in the test directory.
	pathx.RegisterGoctlHome(VarStringHome)
	old := VarStringRemote
	t.Cleanup(func() { VarStringRemote = old })
	VarStringRemote = filepath.Join(t.TempDir(), "templates")
	require.NoError(t, exec.Command("git", "init", "-q", VarStringRemote).Run())
	r := runReport(t)
	require.True(t, r.Success, r.Error)
	VarStringRemote = filepath.Join(t.TempDir(), "missing")
	r = runReport(t)
	require.False(t, r.Success)
	require.Empty(t, r.Created)
	require.Empty(t, r.Preserved)
}

func TestGenerationReportBackupFailure(t *testing.T) {
	setupReport(t)
	tmpDir = VarStringAPI
	r := runReport(t)
	require.False(t, r.Success)
	require.Len(t, r.Created, 13)
}

func TestGenerationReportLegacyParser(t *testing.T) {
	setupReport(t)
	env.Set(t, env.GoctlExperimental, env.ExperimentalOff)
	require.NoError(t, os.WriteFile(VarStringAPI, []byte(apiHasMiddleware), 0644))
	r := runReport(t)
	require.True(t, r.Success, r.Error)
	require.NotEmpty(t, r.Created)
}

func TestGenerationReportFileErrors(t *testing.T) {
	setupReport(t)
	out := generator{dir: VarStringDir, report: &genreport.Report{}}
	require.Error(t, out.genFile(fileGenConfig{filename: "bad\x00name"}))
	require.Error(t, out.genFile(fileGenConfig{filename: "bad.go", builtinTemplate: "{{.Missing}}", data: struct{}{}}))
	require.NoFileExists(t, filepath.Join(VarStringDir, "bad.go"))
	// A broken parent link prevents creating a file even though Lstat finds no file.
	if os.Symlink(filepath.Join(t.TempDir(), "missing"), VarStringDir) == nil {
		require.Error(t, out.genFile(fileGenConfig{filename: "unwritable.go"}))
	}
	require.Empty(t, out.report.Created)
}
