package cmd

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
)

func TestAPIFormatCheck(t *testing.T) {
	if mode := os.Getenv("GOCTL_TEST_FORMAT"); mode != "" {
		env.Set(t, env.GoctlExperimental, mode)
		os.Args = append([]string{"goctl", "api", "format"}, flag.Args()...)
		Execute()
		os.Exit(0)
	}

	for _, mode := range []string{env.ExperimentalOff, env.ExperimentalOn} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			run := func(status int, args ...string) (string, string) {
				t.Helper()
				cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestAPIFormatCheck$", "--"}, args...)...)
				cmd.Env = append(os.Environ(), "GOCTL_TEST_FORMAT="+mode)
				cmd.Dir = dir
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				out, err := cmd.Output()
				if status == 0 {
					require.NoError(t, err, stderr.String())
					require.Empty(t, stderr.String())
					return string(out), ""
				}
				var exit *exec.ExitError
				require.ErrorAs(t, err, &exit)
				require.Equal(t, status, exit.ExitCode(), stderr.String())
				return string(out), stderr.String()
			}
			require.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0755))
			files := map[string]string{
				"demo.api":      "import \"sub/types.api\"\nservice demo-api {\n@handler Ping\nget /ping (Request)\n}\n",
				"sub/types.api": "type Request {\n   Name string\n}\n",
				"ignore.txt":    "invalid",
			}
			for name, data := range files {
				require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(data), 0644))
			}
			out, stderr := run(1, "--dir", ".", "--check")
			require.Equal(t, "demo.api\n"+filepath.Join("sub", "types.api")+"\n", out)
			require.Empty(t, stderr)
			for name, want := range files {
				got, err := os.ReadFile(filepath.Join(dir, name))
				require.NoError(t, err)
				require.Equal(t, want, string(got))
			}

			run(0, "--dir", ".")
			file := filepath.Join(dir, "demo.api")
			stamp := time.Unix(1234567890, 0)
			require.NoError(t, os.Chtimes(file, stamp, stamp))
			out, _ = run(0, "--dir", ".", "--check")
			require.Empty(t, out)
			info, err := os.Stat(file)
			require.NoError(t, err)
			require.True(t, stamp.Equal(info.ModTime()))

			require.NoError(t, os.WriteFile(filepath.Join(dir, "bad.api"), []byte("service {"), 0644))
			out, stderr = run(1, "--dir", ".", "--check")
			require.Empty(t, out)
			require.Contains(t, stderr, "bad.api")
			out, stderr = run(1, "--stdin", "--check")
			require.Empty(t, out)
			require.Contains(t, stderr, "--stdin")
		})
	}
}
