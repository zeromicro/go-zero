package cmd

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRPCInspect(t *testing.T) {
	if os.Getenv("GOCTL_TEST_RPC_INSPECT") == "1" {
		os.Args = append([]string{"goctl"}, flag.Args()...)
		Execute()
		os.Exit(0)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "store.proto")
	const single = `syntax = "proto3";
package store;
option go_package = "./orderbook";
import "common.proto";
service OrderBook {
 rpc GetItem(shared.Key) returns (stream shared.Record);
}
`
	const multi = single + `service StockRoom {
 rpc GetItem(stream shared.Key) returns (stream shared.Record);
}
`
	write := func(data string) { require.NoError(t, os.WriteFile(src, []byte(data), 0644)) }
	write(multi)
	deps := t.TempDir()
	common := filepath.Join(deps, "common.proto")
	require.NoError(t, os.WriteFile(common, []byte(`syntax="proto3"; package shared; message Key {} message Record {}`), 0644))
	run := func(code int, args ...string) string {
		t.Helper()
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestRPCInspect$", "--", "rpc", "inspect", src}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOCTL_TEST_RPC_INSPECT=1", "PATH=")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		require.NotNil(t, cmd.ProcessState, "%v", err)
		require.Equal(t, code, cmd.ProcessState.ExitCode(), "%v %s %s", err, out, stderr.String())
		require.Empty(t, stderr.String())
		return string(out)
	}
	require.JSONEq(t, `{"error":"only one service expected"}`, run(1, "--json"))
	require.JSONEq(t, fmt.Sprintf(`{"source":%q,"services":[
 {"name":"OrderBook","clientFile":"client/orderbook/order_book.go","serverFile":"internal/server/orderbook/order_book_server.go",
 "methods":[{"name":"GetItem","line":6,"request":"shared.Key","response":"shared.Record",
 "clientStreaming":false,"serverStreaming":true,
 "logicFile":"internal/logic/orderbook/get_item_logic.go"}]},
 {"name":"StockRoom","clientFile":"client/stockroom/stock_room.go","serverFile":"internal/server/stockroom/stock_room_server.go",
 "methods":[{"name":"GetItem","line":9,"request":"shared.Key","response":"shared.Record",
 "clientStreaming":true,"serverStreaming":true,
 "logicFile":"internal/logic/stockroom/get_item_logic.go"}]}]}`, src), run(0, "--json", "-m", "--style", "go_zero", "-I", deps))
	data, err := os.ReadFile(src)
	require.NoError(t, err)
	require.Equal(t, multi, string(data))
	write(single)
	require.JSONEq(t, fmt.Sprintf(`{"source":%q,"services":[{"name":"OrderBook","clientFile":"orderbookclient/orderbook.go",
 "methods":[{"name":"GetItem","line":6,"request":"shared.Key","response":"shared.Record",
 "clientStreaming":false,"serverStreaming":true}]}]}`, src), run(0, "--json", "--client-only"))
	table := run(0, "--client=false", "--style=goZero")
	require.Contains(t, table, "internal/logic/getItemLogic.go")
	require.Contains(t, table, "internal/server/orderBookServer.go")
	require.NotContains(t, table, "orderBookClient/")
	require.JSONEq(t, `{"error":"--client-only cannot be combined with --client=false"}`, run(1, "--json", "--client-only", "--client=false"))
	write(`package demo; service Users { rpc GetUser(A) returns (B); rpc Getuser(A) returns (B); }`)
	require.Contains(t, run(1, "--json"), "generate the same file")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}
