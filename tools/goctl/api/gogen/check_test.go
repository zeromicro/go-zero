package gogen

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
)

func runCheck(w io.Writer, asJSON bool) error {
	cmd := &cobra.Command{}
	cmd.Flags().Bool("check", true, "")
	cmd.Flags().Bool("json", asJSON, "")
	cmd.SetOut(w)
	return GoCommand(cmd, nil)
}

func TestCheckGeneration(t *testing.T) {
	for _, mode := range []string{env.ExperimentalOff, env.ExperimentalOn} {
		t.Run(mode, func(t *testing.T) {
			setupReport(t)
			env.Set(t, env.GoctlExperimental, mode)
			first := runReport(t)
			require.True(t, first.Success, first.Error)
			logic := filepath.Join(VarStringDir, "internal/logic/demo/greet_logic.go")
			require.NoError(t, os.WriteFile(logic, []byte("local work"), 0644))
			var buf bytes.Buffer
			require.NoError(t, runCheck(&buf, false))
			require.Empty(t, buf.String())

			updated := strings.Replace(reportAPI, "/greet", "/hello", 1)
			updated = strings.Replace(updated, "Value string", "Value int", 1)
			require.NoError(t, os.WriteFile(VarStringAPI, []byte(updated), 0644))
			tmpDir = filepath.Join(t.TempDir(), "unused")
			missing := "internal/handler/demo/greet_handler_test.go"
			require.NoError(t, os.Remove(filepath.Join(VarStringDir, missing)))
			stamp := time.Unix(1234567890, 0)
			for _, name := range first.Created {
				if name != missing {
					require.NoError(t, os.Chtimes(filepath.Join(VarStringDir, name), stamp, stamp))
				}
			}
			require.Error(t, runCheck(&buf, false))
			require.Equal(t, missing+"\ninternal/handler/routes.go\ninternal/types/demo.go\n", buf.String())
			require.NoDirExists(t, tmpDir)
			require.NoFileExists(t, filepath.Join(VarStringDir, missing))
			for _, name := range first.Created {
				if name != missing {
					info, err := os.Stat(filepath.Join(VarStringDir, name))
					require.NoError(t, err)
					require.True(t, stamp.Equal(info.ModTime()), name)
				}
			}
			for file, want := range map[string]string{VarStringAPI: updated, logic: "local work"} {
				data, err := os.ReadFile(file)
				require.NoError(t, err)
				require.Equal(t, want, string(data))
			}
			r := runReport(t)
			require.True(t, r.Success, r.Error)
			require.Equal(t, []string{missing}, r.Created)
			buf.Reset()
			require.NoError(t, runCheck(&buf, false))
			require.Empty(t, buf.String())
		})
	}
}

func TestCheckExistingModule(t *testing.T) {
	setupReport(t)
	require.ErrorIs(t, runCheck(io.Discard, false), os.ErrNotExist)
	require.NoDirExists(t, VarStringDir)
	require.NoError(t, os.MkdirAll(VarStringDir, 0755))
	require.ErrorContains(t, runCheck(io.Discard, false), "existing Go module")
	require.NoFileExists(t, filepath.Join(VarStringDir, "go.mod"))
	require.NoError(t, os.Mkdir(filepath.Join(VarStringDir, "go.mod"), 0755))
	require.Error(t, runCheck(io.Discard, false))
	require.NoError(t, os.Remove(filepath.Join(VarStringDir, "go.mod")))
	mod := filepath.Join(filepath.Dir(VarStringDir), "go.mod")
	require.NoError(t, os.WriteFile(mod, []byte("invalid"), 0644))
	require.ErrorContains(t, runCheck(io.Discard, false), "missing module")
	require.NoError(t, os.WriteFile(mod, []byte("module example.org/demo\n"), 0644))
	root, project, err := existingPackages(VarStringDir)
	require.NoError(t, err)
	require.Equal(t, "example.org/demo/service", root)
	require.Equal(t, "example.org/demo", project)
	r, w := io.Pipe()
	require.NoError(t, r.Close())
	require.ErrorIs(t, runCheck(w, false), io.ErrClosedPipe)
	entries, err := os.ReadDir(VarStringDir)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestCheckTemplate(t *testing.T) {
	setupReport(t)
	result := runReport(t)
	require.True(t, result.Success, result.Error)
	dir := filepath.Join(VarStringHome, category)
	require.NoError(t, os.MkdirAll(dir, 0755))
	file := filepath.Join(dir, typesTemplateFile)
	require.NoError(t, os.WriteFile(file, []byte("package types\n"), 0644))
	var buf bytes.Buffer
	require.Error(t, runCheck(&buf, false))
	require.Equal(t, "internal/types/demo.go\n", buf.String())
	require.NoError(t, os.WriteFile(file, []byte("{{"), 0644))
	require.ErrorContains(t, runCheck(io.Discard, false), "template")
}

func TestCheckInputs(t *testing.T) {
	setupReport(t)
	require.ErrorContains(t, runCheck(io.Discard, true), "--json")
	VarStringHome = "invalid\x00home"
	require.Error(t, runCheck(io.Discard, false))
	VarStringHome = VarStringAPI
	require.ErrorContains(t, runCheck(io.Discard, false), "template directory")
	require.FileExists(t, VarStringAPI)
	VarStringHome = ""
	VarStringAPI = ""
	require.ErrorContains(t, runCheck(io.Discard, false), "missing -api")
	VarStringDir = ""
	require.ErrorContains(t, runCheck(io.Discard, false), "missing -dir")
}

func TestCheckFileErrors(t *testing.T) {
	dir := t.TempDir()
	out := generator{dir: dir, drift: []string{}}
	cfg := fileGenConfig{overwrite: true}
	info, err := os.Stat(dir)
	require.NoError(t, err)
	require.ErrorContains(t, out.checkFile("routes.go", dir, info, cfg), "not a regular file")

	// The file may disappear between the initial stat and the read.
	file := filepath.Join(dir, "routes.go")
	require.NoError(t, os.WriteFile(file, nil, 0644))
	info, err = os.Stat(file)
	require.NoError(t, err)
	require.NoError(t, os.Remove(file))
	cfg.templateName = "routes"
	require.ErrorIs(t, out.checkFile("routes.go", file, info, cfg), os.ErrNotExist)
	require.NoFileExists(t, file)
}
