package format

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
)

func TestFormatFiles(t *testing.T) {
	for _, mode := range []string{env.ExperimentalOff, env.ExperimentalOn} {
		t.Run(mode, func(t *testing.T) {
			env.Set(t, env.GoctlExperimental, mode)
			dir := t.TempDir()
			clean := filepath.Join(dir, "clean.api")
			dirty := filepath.Join(dir, "dirty.api")
			bad := filepath.Join(dir, "bad.api")
			data := []byte("type Request {\n  Name string\n}\n")
			require.NoError(t, os.WriteFile(clean, data, 0644))
			_, err := formatFiles(dir, false, false, io.Discard)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(dirty, data, 0644))
			require.NoError(t, os.WriteFile(bad, []byte("service {"), 0644))
			require.NoError(t, os.Mkdir(filepath.Join(dir, "empty.api"), 0755))

			var out bytes.Buffer
			changed, err := formatFiles(dir, false, true, &out)
			require.ErrorContains(t, err, bad)
			require.True(t, changed)
			require.Equal(t, dirty+"\n", out.String())
			got, err := os.ReadFile(dirty)
			require.NoError(t, err)
			require.Equal(t, data, got)

			r, w := io.Pipe()
			require.NoError(t, r.Close())
			_, err = formatFiles(dirty, false, true, w)
			require.ErrorContains(t, err, io.ErrClosedPipe.Error())
		})
	}
}

func TestCheckEmptyDirectory(t *testing.T) {
	previous := VarStringDir
	t.Cleanup(func() { VarStringDir = previous })
	VarStringDir = t.TempDir()
	cmd := &cobra.Command{}
	cmd.Flags().Bool("check", true, "")
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	require.NoError(t, GoFormatApi(cmd, nil))
	require.Empty(t, buf.String())
}

func TestCheckPaths(t *testing.T) {
	_, err := formatFiles("", false, true, io.Discard)
	require.ErrorContains(t, err, "missing -dir")
	file := filepath.Join(t.TempDir(), "missing.api")
	_, err = formatFiles(file, false, true, io.Discard)
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = needsFormat(file, false)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestCheckSkipDeclarations(t *testing.T) {
	env.Set(t, env.GoctlExperimental, env.ExperimentalOff)
	file := filepath.Join(t.TempDir(), "demo.api")
	require.NoError(t, os.WriteFile(file, []byte(notFormattedStr), 0644))
	_, err := needsFormat(file, false)
	require.ErrorContains(t, err, "Student")
	changed, err := needsFormat(file, true)
	require.NoError(t, err)
	require.True(t, changed)
}
