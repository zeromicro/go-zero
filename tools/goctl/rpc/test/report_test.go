package test_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/cmd"
)

func TestRPCProtocReport(t *testing.T) {
	if os.Getenv("GOCTL_TEST_RPC_REPORT") == "1" {
		os.Args = append([]string{"goctl"}, flag.Args()...)
		cmd.Execute()
		os.Exit(0)
	}
	binary, err := os.Executable()
	require.NoError(t, err)
	t.Chdir(t.TempDir())
	home := t.TempDir()
	run := func(code int, args ...string) string {
		t.Helper()
		base := []string{"-test.run=^TestRPCProtocReport$", "--", "rpc", "protoc",
			"demo.proto", "--go_out=.", "--go-grpc_out=.", "--zrpc_out=."}
		cmd := exec.Command(binary, append(base, args...)...)
		cmd.Env = append(os.Environ(), "GOCTL_TEST_RPC_REPORT=1", "GOWORK=", "HOME="+home, "USERPROFILE="+home)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		require.NotNil(t, cmd.ProcessState, "%v", err)
		require.Equal(t, code, cmd.ProcessState.ExitCode(), "%v %s %s", err, out, stderr.String())
		require.Empty(t, stderr.String())
		return string(out)
	}
	require.JSONEq(t, `{
  "success": false,
  "created": [],
  "regenerated": [],
  "preserved": [],
  "error": "--client-only cannot be combined with --client=false"
}`, run(1, "--json", "--client-only", "--client=false"))
	require.JSONEq(t, `{
  "success": false,
  "created": [],
  "regenerated": [],
  "preserved": [],
  "error": "missing namingFormat"
}`, run(1, "--json", "--style= "))
	require.NoFileExists(t, "go.mod")
	for _, tool := range []string{"protoc", "protoc-gen-go", "protoc-gen-go-grpc"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("missing %s", tool)
		}
	}
	write := func(path, data string) { require.NoError(t, os.WriteFile(path, []byte(data), 0644)) }
	const source = `syntax="proto3"; package demo; option go_package="./pb";
 message Key {}
 service Store { rpc Get(Key) returns(Key); `
	const imported = `syntax="proto3"; package demo; option go_package="./pb";
 import "common.proto";
 service Store { rpc Get(common.Key) returns(common.Key); }`
	write("demo.proto", imported)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(run(1, "--json")), &result))
	require.Equal(t, false, result["success"])
	require.Contains(t, result["error"], "common.proto")
	require.Empty(t, result["created"])
	require.Empty(t, result["regenerated"])
	require.Empty(t, result["preserved"])
	require.NoFileExists(t, "go.mod")
	require.NoDirExists(t, "etc")
	require.NoDirExists(t, "internal")
	require.NoDirExists(t, "store")

	write("go.mod", "module example.com/demo\n")
	write("demo.proto", source+"}")
	require.JSONEq(t, `{
  "success": true,
  "created": ["demo.go", "etc/demo.yaml", "internal/config/config.go", "internal/logic/getlogic.go", "internal/server/storeserver.go", "internal/svc/servicecontext.go", "store/store.go"],
  "regenerated": [],
  "preserved": []
}`, run(0, "--json"))
	write("internal/logic/getlogic.go", "// custom")
	write("demo.proto", source+"rpc Put(Key) returns(Key);}")
	require.JSONEq(t, `{
  "success": true,
  "created": ["internal/logic/putlogic.go"],
  "regenerated": ["internal/server/storeserver.go", "store/store.go"],
  "preserved": ["demo.go", "etc/demo.yaml", "internal/config/config.go", "internal/logic/getlogic.go", "internal/svc/servicecontext.go"]
}`, run(0, "--json", "--verbose"))
	data, err := os.ReadFile("internal/logic/getlogic.go")
	require.NoError(t, err)
	require.Equal(t, "// custom", string(data))
	require.JSONEq(t, `{
  "success": true,
  "created": [],
  "regenerated": ["store/store.go"],
  "preserved": []
}`, run(0, "--json", "--client-only"))
	require.Contains(t, run(0), "Done.")
	require.JSONEq(t, `{
  "success": true,
  "created": ["internal/logic/store/get_logic.go", "internal/logic/store/put_logic.go", "internal/server/store/store_server.go", "internal/svc/service_context.go"],
  "regenerated": [],
  "preserved": ["demo.go", "etc/demo.yaml", "internal/config/config.go"]
}`, run(0, "--json", "--multiple", "--style=go_zero", "--client=false"))
	require.JSONEq(t, `{
  "success": true,
  "created": ["client/store/store.go"],
  "regenerated": [],
  "preserved": []
}`, run(0, "--json", "--multiple", "--client-only"))
	// A later server write failure should still report the completed scaffold files.
	require.NoError(t, os.MkdirAll("fresh/internal/server/storeserver.go", 0755))
	result = nil
	require.NoError(t, json.Unmarshal([]byte(run(1, "--json", "--zrpc_out=fresh")), &result))
	require.Equal(t, false, result["success"])
	require.Contains(t, result["error"], "storeserver.go")
	require.Equal(t, []any{
		"etc/demo.yaml", "internal/config/config.go", "internal/logic/getlogic.go",
		"internal/logic/putlogic.go", "internal/svc/servicecontext.go",
	}, result["created"])
	require.FileExists(t, "fresh/etc/demo.yaml")
	require.Empty(t, result["preserved"])
	require.Empty(t, result["regenerated"])
}
