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

func TestAPIInspectJSON(t *testing.T) {
	if os.Getenv("GOCTL_TEST_INSPECT") == "1" {
		env.Set(t, env.GoctlExperimental, env.ExperimentalOn)
		os.Args = append([]string{"goctl"}, flag.Args()...)
		Execute()
		os.Exit(0)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "demo.api")
	run := func(args ...string) ([]byte, error) {
		base := []string{"-test.run=^TestAPIInspectJSON$", "--", "api", "inspect", "--api", file, "--json"}
		cmd := exec.Command(os.Args[0], append(base, args...)...)
		cmd.Env = append(os.Environ(), "GOCTL_TEST_INSPECT=1")
		cmd.Dir = dir
		return cmd.Output()
	}
	stdout, err := run()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode())
	require.Empty(t, exit.Stderr)
	require.Contains(t, string(stdout), `"error":`)
	require.NoError(t, os.WriteFile(file, []byte("service demo-api {\n @handler Ping\n get /ping\n}\ntype PingReq {\n Id int64\n}\n"), 0644))
	stdout, err = run()
	require.NoError(t, err)
	require.JSONEq(t, fmt.Sprintf(`{
 "service":"demo-api",
 "routes":[{
 "source":{"file":%q,"line":3},
 "method":"GET","path":"/ping","group":"","handler":"Ping",
 "request":"","response":"","middleware":[],
 "handlerFile":"internal/handler/pinghandler.go",
 "logicFile":"internal/logic/pinglogic.go"
 }]
 }`, file), string(stdout))
	stdout, err = run("--type", "PingReq")
	require.NoError(t, err)
	require.JSONEq(t, `{"name":"PingReq","fields":[{"name":"Id","type":"int64","tag":""}]}`, string(stdout))
	stdout, err = run("--type", "Missing")
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode())
	require.Empty(t, exit.Stderr)
	require.JSONEq(t, `{"error":"type \"Missing\" not found"}`, string(stdout))

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}
