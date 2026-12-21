package cmd

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/internal/genreport"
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

func TestModelDDLJSON(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	const ddl = "CREATE TABLE users (id bigint NOT NULL AUTO_INCREMENT, name varchar(50) NOT NULL, PRIMARY KEY (id));"
	require.NoError(t, os.WriteFile(filepath.Join(root, "demo.sql"), []byte(ddl), 0644))
	run := func(dir string, success bool) genreport.Report {
		t.Helper()
		return runModelJSON(t, root, home, success, "mysql", "ddl", "--src", "demo.sql", "--dir", dir)
	}
	fresh := run("out", true)
	require.Equal(t, []string{"usersmodel.go", "usersmodel_gen.go", "vars.go"}, fresh.Created)
	require.Empty(t, fresh.Regenerated)
	require.Empty(t, fresh.Preserved)
	for _, name := range []string{"usersmodel.go", "vars.go"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, "out", name), []byte("// local"), 0644))
	}
	again := run("out", true)
	require.Empty(t, again.Created)
	require.Equal(t, []string{"usersmodel_gen.go"}, again.Regenerated)
	require.Equal(t, []string{"usersmodel.go", "vars.go"}, again.Preserved)
	for _, name := range again.Preserved {
		data, err := os.ReadFile(filepath.Join(root, "out", name))
		require.NoError(t, err)
		require.Equal(t, "// local", string(data))
	}
	require.NoError(t, os.MkdirAll(filepath.Join(root, "blocked", "vars.go"), 0755))
	blocked := run("blocked", false)
	require.Contains(t, blocked.Error, "vars.go")
	require.Empty(t, blocked.Created)
	require.Empty(t, blocked.Regenerated)
	require.Empty(t, blocked.Preserved)

	// The shared template runs only after all table files have been saved.
	require.NoError(t, os.MkdirAll(filepath.Join(home, "model"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(home, "model", "err.tpl"), []byte("{{"), 0644))
	partial := run("partial", false)
	require.Contains(t, partial.Error, "template parse error")
	require.Equal(t, []string{"usersmodel.go", "usersmodel_gen.go"}, partial.Created)
	require.Empty(t, partial.Regenerated)
	require.Empty(t, partial.Preserved)
	require.NoFileExists(t, filepath.Join(root, "partial", "vars.go"))
}

func runModelJSON(t *testing.T, root, home string, success bool, args ...string) genreport.Report {
	t.Helper()
	isDDL := args[0] == "mysql"
	args = append([]string{"-test.run=^TestModelCommandProcess$", "--"}, args...)
	cmd := exec.Command(os.Args[0], append(args, "--home", home, "--json")...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOCTL_TEST_MODEL_PROCESS=1", "HOME="+home, "USERPROFILE="+home)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if isDDL {
		require.Contains(t, stderr.String(), "DEFAULT")
	} else {
		require.Empty(t, stderr.String())
	}
	if success {
		require.NoError(t, err)
	} else {
		var exit *exec.ExitError
		require.ErrorAs(t, err, &exit)
		require.Equal(t, 1, exit.ExitCode())
		require.NotContains(t, stderr.String(), "Usage:")
	}
	var result genreport.Report
	require.NoError(t, json.Unmarshal(data, &result), string(data))
	require.Equal(t, success, result.Success)
	require.NotNil(t, result.Created)
	require.NotNil(t, result.Regenerated)
	require.NotNil(t, result.Preserved)
	return result
}

func TestModelMongoJSON(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	run := func(dir string, success bool) genreport.Report {
		t.Helper()
		return runModelJSON(t, root, home, success, "mongo", "-t", "User", "--style", "go_zero", "--dir", dir)
	}
	fresh := run("out", true)
	require.Equal(t, []string{"error.go", "user_model.go", "user_model_gen.go", "user_types.go"}, fresh.Created)
	require.Empty(t, fresh.Regenerated)
	require.Empty(t, fresh.Preserved)
	preserved := []string{"error.go", "user_model.go", "user_types.go"}
	for _, name := range preserved {
		require.NoError(t, os.WriteFile(filepath.Join(root, "out", name), []byte("// local"), 0644))
	}
	again := run("out", true)
	require.Empty(t, again.Created)
	require.Equal(t, []string{"user_model_gen.go"}, again.Regenerated)
	require.Equal(t, preserved, again.Preserved)
	for _, name := range preserved {
		data, err := os.ReadFile(filepath.Join(root, "out", name))
		require.NoError(t, err)
		require.Equal(t, "// local", string(data))
	}
	require.NoError(t, os.MkdirAll(filepath.Join(root, "blocked", "error.go"), 0755))
	blocked := run("blocked", false)
	require.Contains(t, blocked.Error, "error.go")
	require.Empty(t, blocked.Created)
	require.Empty(t, blocked.Regenerated)
	require.Empty(t, blocked.Preserved)

	require.NoError(t, os.MkdirAll(filepath.Join(home, "mongo"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(home, "mongo", "err.tpl"), []byte("{{"), 0644))
	partial := run("partial", false)
	require.Contains(t, partial.Error, "template parse error")
	require.Equal(t, []string{"user_model.go", "user_model_gen.go", "user_types.go"}, partial.Created)
	require.Empty(t, partial.Regenerated)
	require.Empty(t, partial.Preserved)
	require.NoFileExists(t, filepath.Join(root, "partial", "error.go"))
}
