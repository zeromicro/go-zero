package cmd

import (
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
)

func TestAPIGoOutput(t *testing.T) {
	// Execute exits on failure. Check stdout and exit status in a child process.
	if os.Getenv("GOCTL_TEST_GENERATE") == "1" {
		env.Set(t, env.GoctlExperimental, env.ExperimentalOn)
		os.Args = append([]string{"goctl"}, flag.Args()...)
		Execute()
		os.Exit(0)
	}
	root := t.TempDir()
	// A backup warning must not contaminate JSON on stdout.
	backup := filepath.Join(root, "goctl")
	require.NoError(t, os.MkdirAll(backup, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(backup, "demo-invalid"), nil, 0644))
	require.NoError(t, os.WriteFile(filepath.Join(backup, "demo-1"), nil, 0644))
	file := filepath.Join(root, "demo.api")
	require.NoError(t, os.WriteFile(file, []byte("service demo-api {\n @handler Ping\n get /ping\n}\n"), 0644))
	run := func(flags ...string) ([]byte, error) {
		args := []string{"-test.run=^TestAPIGoOutput$", "--", "api", "go", "--dir", filepath.Join(root, "service"), "--home", root}
		cmd := exec.Command(os.Args[0], append(args, flags...)...)
		cmd.Env = append(os.Environ(), "GOCTL_TEST_GENERATE=1", "TMPDIR="+root, "TMP="+root, "TEMP="+root)
		return cmd.Output()
	}
	stdout, err := run("--api", file)
	require.NoError(t, err)
	require.Contains(t, string(stdout), "Done.")
	stdout, err = run("--api", file, "--json")
	require.NoError(t, err)
	var result struct {
		Success                bool
		Regenerated, Preserved []string
	}
	require.NoError(t, json.Unmarshal(stdout, &result))
	require.True(t, result.Success)
	require.Contains(t, result.Regenerated, "internal/handler/routes.go")
	require.Contains(t, result.Preserved, "internal/logic/pinglogic.go")
	stdout, err = run("--api", file, "--check")
	require.NoError(t, err)
	require.Empty(t, stdout)
	require.NoError(t, os.WriteFile(file, []byte("service demo-api {\n @handler Ping\n get /health\n}\n"), 0644))
	stdout, err = run("--api", file, "--check")
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode())
	require.Equal(t, "internal/handler/routes.go\n", string(stdout))
	require.Empty(t, exit.Stderr)

	stdout, err = run("--api", file, "--check", "--remote", "invalid")
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode())
	require.Empty(t, stdout)
	require.Contains(t, string(exit.Stderr), "--remote")

	stdout, err = run("--json")
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode())
	require.Empty(t, exit.Stderr)
	require.JSONEq(t, `{"success":false,"created":[],"regenerated":[],"preserved":[],"error":"missing -api"}`, string(stdout))
}

func TestAPIRemoteCloneFailure(t *testing.T) {
	if os.Getenv("GOCTL_TEST_API_REMOTE") == "1" {
		os.Args = append([]string{"goctl", "api"}, flag.Args()...)
		Execute()
		os.Exit(0)
	}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"go", []string{"go", "--api", "demo.api", "--dir", "service"}},
		{"json", []string{"go", "--api", "demo.api", "--dir", "service", "--json"}},
		{"new", []string{"new", "demo"}},
		{"existing service", []string{"new", "demo"}},
		{"template", []string{"-o", "out.api"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, home := t.TempDir(), t.TempDir()
			const source = "service demo-api {\n @handler Ping\n get /ping\n}\n"
			file := filepath.Join(root, "demo.api")
			if tc.name == "existing service" {
				file = filepath.Join(root, "demo", "demo.api")
				require.NoError(t, os.Mkdir(filepath.Dir(file), 0755))
			}
			require.NoError(t, os.WriteFile(file, []byte(source), 0644))
			args := append([]string{"-test.run=^TestAPIRemoteCloneFailure$", "--"}, tc.args...)
			cmd := exec.Command(os.Args[0], append(args, "--home", home, "--remote", filepath.Join(home, "missing.git"))...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GOCTL_TEST_API_REMOTE=1", "HOME="+home, "USERPROFILE="+home)
			out, err := cmd.Output()
			var exit *exec.ExitError
			require.ErrorAs(t, err, &exit)
			require.Equal(t, 1, exit.ExitCode())
			require.NotContains(t, string(out), "Done.")
			if tc.name == "json" {
				var report struct {
					Success                         bool
					Created, Regenerated, Preserved []string
					Error                           string
				}
				require.NoError(t, json.Unmarshal(out, &report))
				require.False(t, report.Success)
				require.Contains(t, report.Error, "clone API templates")
				require.Empty(t, report.Created)
				require.Empty(t, report.Regenerated)
				require.Empty(t, report.Preserved)
			} else {
				require.Contains(t, string(exit.Stderr), "clone API templates")
			}
			entries, err := os.ReadDir(root)
			require.NoError(t, err)
			require.Len(t, entries, 1)
			got, err := os.ReadFile(file)
			require.NoError(t, err)
			require.Equal(t, source, string(got))
		})
	}
}
