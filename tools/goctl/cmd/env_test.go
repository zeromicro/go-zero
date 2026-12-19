package cmd

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnvCheckMissingTools(t *testing.T) {
	if os.Getenv("GOCTL_TEST_ENV_CHECK") == "1" {
		os.Args = []string{"goctl", "env", "check"}
		Execute()
		os.Exit(0)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestEnvCheckMissingTools$")
	cmd.Env = append(os.Environ(), "GOCTL_TEST_ENV_CHECK=1", "PATH="+t.TempDir())
	_, err := cmd.Output()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode())
	require.Contains(t, string(exit.Stderr), "protoc, protoc-gen-go, protoc-gen-go-grpc")
	require.NotContains(t, string(exit.Stderr), "Usage:")
}
