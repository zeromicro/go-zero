package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestZRPCRejectsConflictingClientFlagsBeforeWriting(t *testing.T) {
	oldClient, oldClientOnly := VarBoolClient, VarBoolClientOnly
	oldGoOut, oldGrpcOut, oldZrpcOut := VarStringSliceGoOut, VarStringSliceGoGRPCOut, VarStringZRPCOut
	t.Cleanup(func() {
		VarBoolClient, VarBoolClientOnly = oldClient, oldClientOnly
		VarStringSliceGoOut, VarStringSliceGoGRPCOut, VarStringZRPCOut = oldGoOut, oldGrpcOut, oldZrpcOut
	})
	output := filepath.Join(t.TempDir(), "not-created")
	VarBoolClient, VarBoolClientOnly = false, true
	VarStringSliceGoOut = []string{output}
	VarStringSliceGoGRPCOut = []string{output}
	VarStringZRPCOut = output
	require.EqualError(t, ZRPC(nil, []string{"service.proto"}), "--client-only cannot be combined with --client=false")
	require.NoDirExists(t, output)
}

func TestZRPCRejectsInvalidProtoBeforeSetup(t *testing.T) {
	oldGo, oldGRPC, oldZRPC := VarStringSliceGoOut, VarStringSliceGoGRPCOut, VarStringZRPCOut
	oldPaths := VarStringSliceProtoPath
	t.Cleanup(func() {
		VarStringSliceGoOut, VarStringSliceGoGRPCOut, VarStringZRPCOut = oldGo, oldGRPC, oldZRPC
		VarStringSliceProtoPath = oldPaths
	})

	for _, tc := range []struct {
		name, source, want string
	}{
		{"missing source", "", "demo.proto"},
		{"malformed source", "package demo; service Demo {", "expected"},
		{"no service", "package demo; message Request {}", "rpc service not found"},
		{"multiple services", "package demo; service A {} service B {}", "only one service expected"},
		{"malformed import", `import "common.proto"; package demo; service Demo {}`, "expected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join(root, "demo.proto")
			if tc.source != "" {
				require.NoError(t, os.WriteFile(src, []byte(tc.source), 0644))
			}
			include := filepath.Join(root, "include")
			require.NoError(t, os.Mkdir(include, 0755))
			require.NoError(t, os.WriteFile(filepath.Join(include, "common.proto"), []byte("message Broken {"), 0644))
			VarStringSliceProtoPath = []string{include}
			VarStringSliceGoOut = []string{filepath.Join(root, "pb")}
			VarStringSliceGoGRPCOut = []string{filepath.Join(root, "grpc")}
			VarStringZRPCOut = filepath.Join(root, "service")

			require.ErrorContains(t, ZRPC(nil, []string{src}), tc.want)
			require.NoDirExists(t, VarStringSliceGoOut[0])
			require.NoDirExists(t, VarStringSliceGoGRPCOut[0])
			require.NoDirExists(t, VarStringZRPCOut)
		})
	}
}
