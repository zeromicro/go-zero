package generator

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/util/format"
)

func TestInspectCommand(t *testing.T) {
	src := rpcFilenameFixture(t, `service UserDirectory { rpc Lookup(Input) returns (Output); }`)
	var out bytes.Buffer
	run := func(w io.Writer, json bool, style string) error {
		out.Reset()
		cmd := &cobra.Command{}
		cmd.SetOut(w)
		flags := cmd.Flags()
		flags.Bool("json", json, "")
		flags.Bool("client", true, "")
		flags.String("style", style, "")
		return InspectCommand(cmd, []string{src})
	}
	require.NoError(t, run(&out, false, "go_zero"))
	require.Contains(t, out.String(), "userdirectory/user_directory.go")
	require.NoError(t, run(&out, true, "gozero"))
	require.Contains(t, out.String(), `"logicFile":"internal/logic/lookuplogic.go"`)
	require.ErrorIs(t, run(&out, false, "invalid"), format.ErrNamingFormat)
	require.Empty(t, out.String())
	require.Error(t, run(&out, true, " "))
	require.JSONEq(t, `{"error":"missing namingFormat"}`, out.String())
	r, w := io.Pipe()
	require.NoError(t, r.Close())
	require.ErrorIs(t, run(w, true, "invalid"), io.ErrClosedPipe)

	src = filepath.Join(t.TempDir(), "missing.proto")
	require.ErrorIs(t, run(&out, true, "gozero"), os.ErrNotExist)
	require.Contains(t, out.String(), "missing.proto")
}

func TestInspectImports(t *testing.T) {
	src := rpcFilenameFixture(t, `import "common.proto";
 service Pb { rpc Lookup(shared.Key) returns (Output); }`)
	c := &ZRpcContext{Src: src, IsGenClient: true}
	// Missing imports are skipped by the generator's parser.
	report, err := inspectRPC(c, "go_zero")
	require.NoError(t, err)
	require.Equal(t, "pb_client/pb.go", report.Services[0].ClientFile)
	require.Equal(t, "shared.Key", report.Services[0].Methods[0].Request)
	_, err = inspectRPC(c, "invalid")
	require.ErrorIs(t, err, format.ErrNamingFormat)
	c.ProtoPaths = []string{t.TempDir()}
	require.NoError(t, os.WriteFile(filepath.Join(c.ProtoPaths[0], "common.proto"), []byte("message {"), 0644))
	_, err = inspectRPC(c, "go_zero")
	require.Error(t, err)
}
