package validate

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
)

const validAPI = "service demo-api {\n @handler Ping\n get /ping\n}\n"

func command(t *testing.T, filename string, asJSON bool, out io.Writer) *cobra.Command {
	t.Helper()
	old := VarStringAPI
	t.Cleanup(func() { VarStringAPI = old })
	VarStringAPI = filename
	cmd := &cobra.Command{}
	cmd.Flags().Bool("json", asJSON, "")
	cmd.SetOut(out)
	return cmd
}

func TestValidateOutput(t *testing.T) {
	for _, mode := range []string{env.ExperimentalOn, env.ExperimentalOff} {
		t.Run(mode, func(t *testing.T) {
			env.Set(t, env.GoctlExperimental, mode)
			file := filepath.Join(t.TempDir(), "demo.api")
			require.NoError(t, os.WriteFile(file, []byte(validAPI), 0644))
			var buf bytes.Buffer
			require.NoError(t, GoValidateApi(command(t, file, false, &buf), nil))
			require.Contains(t, buf.String(), "api format ok")
			buf.Reset()
			require.NoError(t, GoValidateApi(command(t, file, true, &buf), nil))
			require.JSONEq(t, `{"valid":true,"diagnostics":[]}`, buf.String())
		})
	}
}

func TestDiagnostics(t *testing.T) {
	env.Set(t, env.GoctlExperimental, env.ExperimentalOn)
	tests := []struct {
		name, source, code string
		line, column       int
	}{
		{"syntax", "service {", "syntax", 1, 9},
		{"duplicate", "type Foo {}\ntype Foo {}", "duplicate_declaration", 2, 6},
		{"response", "service demo-api {\n @handler Get\n get /demo returns (Missing)\n}", "undefined_type", 3, 21},
		{"no service", "type Foo {}", "missing_service", 0, 0},
		{"empty", "", "input", 0, 0},
		{"whitespace", "   \n", "input", 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "demo.api")
			require.NoError(t, os.WriteFile(file, []byte(tc.source), 0644))
			var buf bytes.Buffer
			err := GoValidateApi(command(t, file, true, &buf), nil)
			require.Error(t, err)
			var got result
			require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
			require.Equal(t, result{Diagnostics: []diagnostic{{Code: tc.code, File: file, Line: tc.line, Column: tc.column, Message: err.Error()}}}, got)
		})
	}
}

func TestImportedDiagnostics(t *testing.T) {
	env.Set(t, env.GoctlExperimental, env.ExperimentalOn)
	root := t.TempDir()
	file := filepath.Join(root, "demo.api")
	imported := filepath.Join(root, "shared", "demo.api")
	require.NoError(t, os.WriteFile(file, []byte("import \"shared/demo.api\"\n"+validAPI), 0644))
	var buf bytes.Buffer
	cmd := command(t, file, true, &buf)
	require.Error(t, GoValidateApi(cmd, nil))
	var report result
	require.NoError(t, json.Unmarshal(buf.Bytes(), &report))
	require.Len(t, report.Diagnostics, 1)
	require.Equal(t, imported, report.Diagnostics[0].File)
	require.Equal(t, "input", report.Diagnostics[0].Code)

	require.NoError(t, os.MkdirAll(filepath.Dir(imported), 0755))
	require.NoError(t, os.WriteFile(imported, []byte("type Reply {\n Value BadType\n Other Missing\n}\n"), 0644))
	buf.Reset()
	require.Error(t, GoValidateApi(cmd, nil))
	require.NoError(t, json.Unmarshal(buf.Bytes(), &report))
	require.Len(t, report.Diagnostics, 2)
	for i, d := range report.Diagnostics {
		require.Equal(t, imported, d.File)
		require.Equal(t, "undefined_type", d.Code)
		require.Equal(t, i+2, d.Line)
		require.Equal(t, 8, d.Column)
	}
}

func TestValidationFailures(t *testing.T) {
	env.Set(t, env.GoctlExperimental, env.ExperimentalOff)
	var buf bytes.Buffer
	require.Error(t, GoValidateApi(command(t, "", true, &buf), nil))
	require.JSONEq(t, `{"valid":false,"diagnostics":[{"code":"input","message":"missing -api"}]}`, buf.String())
	buf.Reset()
	file := filepath.Join(t.TempDir(), "demo.api")
	require.Error(t, GoValidateApi(command(t, file, true, &buf), nil))
	require.Contains(t, buf.String(), `"code":"input"`)
	reader, writer := io.Pipe()
	require.NoError(t, reader.Close())
	require.ErrorIs(t, GoValidateApi(command(t, file, true, writer), nil), io.ErrClosedPipe)
}
