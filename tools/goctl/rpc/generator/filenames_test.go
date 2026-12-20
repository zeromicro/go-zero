package generator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/rpc/parser"
	"github.com/zeromicro/go-zero/tools/goctl/util/format"
)

const methodCollision = `service Users {
 rpc GetUser(Input) returns (Output);
 rpc Getuser(Input) returns (Output);
}`

const serviceCollision = `service UserRole { rpc Ping(Input) returns (Output); }
service Userrole { rpc Pong(Input) returns (Output); }`

func rpcFilenameFixture(t *testing.T, services string) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "demo.proto")
	const header = `syntax = "proto3";
package demo;
option go_package = "./pb";
message Input {}
message Output {}
`
	require.NoError(t, os.WriteFile(src, []byte(header+services), 0644))
	return src
}

func TestGenerateRejectsFilenameCollisions(t *testing.T) {
	for _, tc := range []struct {
		name, services       string
		multiple, clientOnly bool
		want                 string
	}{
		{"single", methodCollision, false, false, `"Users.GetUser" and "Users.Getuser" generate the same file "internal/logic/getuserlogic.go"`},
		{"grouped", methodCollision, true, false, `"Users.GetUser" and "Users.Getuser" generate the same file "internal/logic/users/getuserlogic.go"`},
		{"server", serviceCollision, true, false, `"UserRole" and "Userrole" generate the same file "internal/server/userrole/userroleserver.go"`},
		{"client", serviceCollision, true, true, `"UserRole" and "Userrole" generate the same file "client/userrole/userrole.go"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "output")
			err := NewGenerator("gozero", false).Generate(&ZRpcContext{
				Src:      rpcFilenameFixture(t, tc.services),
				GoOutput: out, GrpcOutput: out, Output: out,
				Multiple: tc.multiple, ClientOnly: tc.clientOnly, IsGenClient: true,
				TemplateHome: filepath.Join(out, "templates"),
			})
			require.EqualError(t, err, tc.want)
			require.NoDirExists(t, out)
		})
	}
}

func TestCheckFilenames(t *testing.T) {
	parse := func(services string) parser.Proto {
		t.Helper()
		proto, err := parser.NewDefaultProtoParser().Parse(rpcFilenameFixture(t, services), true)
		require.NoError(t, err)
		return proto
	}
	g := NewGenerator("gozero", false)
	methods := parse(methodCollision)
	require.NoError(t, g.checkFilenames(methods, &ZRpcContext{IsGenClient: true, ClientOnly: true}))
	grouped := &ZRpcContext{Multiple: true, IsGenClient: true}
	separate := parse(`service Users { rpc Ping(Input) returns (Output); }
service Teams { rpc Ping(Input) returns (Output); }`)
	require.NoError(t, g.checkFilenames(separate, grouped))

	g.cfg.NamingFormat = "go_zero"
	require.NoError(t, g.checkFilenames(methods, &ZRpcContext{}))
	require.NoError(t, g.checkFilenames(parse(serviceCollision), grouped))

	g.cfg.NamingFormat = "invalid"
	require.ErrorIs(t, g.checkFilenames(methods, &ZRpcContext{}), format.ErrNamingFormat)
}
