package cmd

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestModelCommandProcess(t *testing.T) {
	if os.Getenv("GOCTL_TEST_MODEL_PROCESS") == "1" {
		os.Args = append([]string{"goctl", "model"}, flag.Args()...)
		Execute()
		os.Exit(0)
	}
}

func runModelFailure(t *testing.T, root, home string, args ...string) string {
	t.Helper()
	args = append([]string{"-test.run=^TestModelCommandProcess$", "--"}, args...)
	args = append(args, "--dir", "out")
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOCTL_TEST_MODEL_PROCESS=1", "HOME="+home, "USERPROFILE="+home)
	output, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode())
	require.NotContains(t, string(output), "Done.")
	require.NoDirExists(t, filepath.Join(root, "out"))
	return string(output)
}

func TestModelDatasourceMissingArguments(t *testing.T) {
	for _, tc := range []struct {
		db, flag, want string
	}{
		{"mysql", "--table", "expected data source of mysql"},
		{"mysql", "--url", "expected table or table globbing patterns"},
		{"pg", "--table", "expected data source of postgresql"},
		{"pg", "--url", "expected table or table globbing patterns"},
	} {
		t.Run(tc.db+" with only "+tc.flag, func(t *testing.T) {
			output := runModelFailure(t, t.TempDir(), t.TempDir(), tc.db, "datasource", tc.flag, "users")
			require.Contains(t, output, tc.want)
		})
	}
}

func TestModelRemoteCloneFailure(t *testing.T) {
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
			args := append(tc.args, "--home", home, "--remote", filepath.Join(home, "missing.git"))
			output := runModelFailure(t, root, home, args...)
			require.Contains(t, output, "clone model templates")
			require.NotContains(t, output, "expected data source")
		})
	}
}
