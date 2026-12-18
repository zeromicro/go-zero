package cmd

import (
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAPIGoPreviewJSON(t *testing.T) {
	// Execute exits on errors. Run it in a child to check both output streams.
	if os.Getenv("GOCTL_TEST_PREVIEW") == "1" {
		os.Args = append([]string{"goctl"}, flag.Args()...)
		Execute()
		os.Exit(0)
	}
	root := t.TempDir()
	api := filepath.Join(root, "demo.api")
	dir := filepath.Join(root, "out")
	require.NoError(t, os.WriteFile(api, []byte("service demo-api {\n @handler Ping\n get /ping\n}\n"), 0644))
	run := func(flags ...string) ([]byte, error) {
		args := []string{"-test.run=^TestAPIGoPreviewJSON$", "--", "api", "go", "--api", api, "--dir", dir}
		cmd := exec.Command(os.Args[0], append(args, flags...)...)
		cmd.Env = append(os.Environ(), "GOCTL_TEST_PREVIEW=1")
		return cmd.Output()
	}
	stdout, err := run("--dry-run", "--json")
	require.NoError(t, err)
	var result struct {
		Changes []map[string]string `json:"changes"`
	}
	require.NoError(t, json.Unmarshal(stdout, &result))
	require.Contains(t, result.Changes, map[string]string{"file": "internal/handler/routes.go", "action": "create"})
	stdout, err = run("--json")
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode())
	require.Empty(t, stdout)
	require.Contains(t, string(exit.Stderr), "--json requires --dry-run")
	// Text mode retains the existing CLI error output.
	stdout, err = run("--dry-run", "--style", "invalid")
	require.ErrorAs(t, err, &exit)
	require.Contains(t, string(stdout), "unsupported format")
	require.NoDirExists(t, dir)
}
