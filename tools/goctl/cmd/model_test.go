package cmd

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestModelRemoteCloneFailure(t *testing.T) {
	if os.Getenv("GOCTL_TEST_MODEL_REMOTE") == "1" {
		os.Args = append([]string{"goctl", "model"}, flag.Args()...)
		Execute()
		os.Exit(0)
	}

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"mysql ddl", []string{"mysql", "ddl", "--src", "users.sql"}},
		{"mysql datasource", []string{"mysql", "datasource", "--table", "users"}},
		{"pg datasource", []string{"pg", "datasource", "--table", "users"}},
		{"mongo", []string{"mongo", "--type", "User"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, home := t.TempDir(), t.TempDir()
			const ddl = "CREATE TABLE users (id bigint NOT NULL PRIMARY KEY AUTO_INCREMENT);"
			require.NoError(t, os.WriteFile(filepath.Join(root, "users.sql"), []byte(ddl), 0644))
			args := append([]string{"-test.run=^TestModelRemoteCloneFailure$", "--"}, tc.args...)
			args = append(args, "--dir", "out", "--home", home, "--remote", filepath.Join(home, "missing.git"))
			cmd := exec.Command(os.Args[0], args...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GOCTL_TEST_MODEL_REMOTE=1", "HOME="+home, "USERPROFILE="+home)
			output, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			require.ErrorAs(t, err, &exit)
			require.Equal(t, 1, exit.ExitCode())
			require.Contains(t, string(output), "clone model templates")
			require.NotContains(t, string(output), "Done.")
			require.NotContains(t, string(output), "expected data source")
			require.NoDirExists(t, filepath.Join(root, "out"))
		})
	}
}
