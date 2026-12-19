package cmd

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
)

func TestAPIValidateJSON(t *testing.T) {
	// Execute exits on failure. Check the exit status and streams in a child process.
	if os.Getenv("GOCTL_TEST_VALIDATE") == "1" {
		env.Set(t, env.GoctlExperimental, env.ExperimentalOn)
		os.Args = append([]string{"goctl"}, flag.Args()...)
		Execute()
		os.Exit(0)
	}
	file := filepath.Join(t.TempDir(), "demo.api")
	require.NoError(t, os.WriteFile(file, []byte("service demo-api {\n @handler Get\n get /demo returns (Missing)\n}\n"), 0644))
	cmd := exec.Command(os.Args[0], "-test.run=^TestAPIValidateJSON$", "--", "api", "validate", "--api", file, "--json")
	cmd.Env = append(os.Environ(), "GOCTL_TEST_VALIDATE=1")
	stdout, err := cmd.Output()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode())
	require.Empty(t, exit.Stderr)
	require.JSONEq(t, fmt.Sprintf(`{"valid":false,"diagnostics":[{"code":"undefined_type","file":%q,"line":3,"column":21,"message":"type Missing not defined"}]}`, file), string(stdout))
}
