package gogen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
)

func inspectCommand(file, style string, asJSON bool, out io.Writer, flags ...string) error {
	cmd := &cobra.Command{}
	cmd.Flags().String("api", file, "")
	cmd.Flags().String("style", style, "")
	cmd.Flags().Bool("json", asJSON, "")
	cmd.Flags().Bool("types", false, "")
	if err := cmd.ParseFlags(flags); err != nil {
		return err
	}
	cmd.SetOut(out)
	return InspectCommand(cmd, nil)
}

func TestInspectRoutes(t *testing.T) {
	setupReport(t)
	const source = `import "extra.api"
type Request {
 Id string
}
type Reply {
 Name string
}
@server (
 prefix: /v1
 group: accounts
 middleware: Trace,Audit
)
service demo-api {
 @handler GetUserHandler
 get /users/:id (Request) returns (Reply)
}
@server (
 prefix: /admin
 group: staff
)
service demo-api {
 @handler GetUserHandler
 get /users/:id (Request) returns (Reply)
}
`
	const extra = `service demo-api {
 @handler PostPing
 post /ping
 @handler Ping
 get /ping
}
`
	root := filepath.Dir(VarStringAPI)
	files := map[string]string{VarStringAPI: source, filepath.Join(root, "extra.api"): extra}
	for file, data := range files {
		require.NoError(t, os.WriteFile(file, []byte(data), 0644))
	}
	var buf bytes.Buffer
	require.NoError(t, inspectCommand(VarStringAPI, "go_zero", true, &buf))
	var got inspection
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	require.Equal(t, "demo-api", got.Service)
	require.Len(t, got.Routes, 4)
	require.Equal(t, "/admin/users/:id", got.Routes[0].Path)
	require.Equal(t, "internal/logic/staff/get_user_logic.go", got.Routes[0].LogicFile)
	require.Equal(t, "GET", got.Routes[1].Method)
	require.Equal(t, "/ping", got.Routes[1].Path)
	require.Equal(t, "POST", got.Routes[2].Method)
	require.Equal(t, "/ping", got.Routes[2].Path)
	require.Equal(t, []string{}, got.Routes[1].Middleware)
	require.Equal(t, routeInfo{
		Source: spec.RouteSource{File: VarStringAPI, Line: 15},
		Method: "GET", Path: "/v1/users/:id", Group: "accounts", Handler: "GetUserHandler",
		Request: "Request", Response: "Reply", Middleware: []string{"Trace", "Audit"},
		HandlerFile: "internal/handler/accounts/get_user_handler.go",
		LogicFile:   "internal/logic/accounts/get_user_logic.go",
	}, got.Routes[3])

	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	require.Len(t, entries, len(files))
	for file, data := range files {
		actual, err := os.ReadFile(file)
		require.NoError(t, err)
		require.Equal(t, data, string(actual))
	}

	// Compare expected paths against actual generation only after checking for writes.
	report := runReport(t)
	require.True(t, report.Success, report.Error)
	for _, route := range got.Routes {
		require.Contains(t, report.Created, route.HandlerFile)
		require.Contains(t, report.Created, route.LogicFile)
	}
}

func TestInspectText(t *testing.T) {
	setupReport(t)
	var buf bytes.Buffer
	require.NoError(t, inspectCommand(VarStringAPI, "gozero", false, &buf))
	require.Contains(t, buf.String(), "/greet")
	require.Contains(t, buf.String(), "internal/handler/demo/greethandler.go")
	require.Contains(t, buf.String(), "internal/logic/demo/greetlogic.go")
}

func TestInspectErrors(t *testing.T) {
	setupReport(t)
	var buf bytes.Buffer
	require.ErrorContains(t, inspectCommand(VarStringAPI, "gozero", false, &buf, "--types"), "--types requires --json")
	require.ErrorContains(t, inspectCommand("", "gozero", false, &buf), "missing -api")
	require.Empty(t, buf.String())
	require.Error(t, inspectCommand(VarStringAPI, "invalid", true, &buf))
	require.JSONEq(t, `{"error":"unsupported format"}`, buf.String())

	require.NoError(t, os.WriteFile(VarStringAPI, []byte("service demo-api {\n @handler GetUser\n get /user\n @handler Getuser\n get /profile\n}\n"), 0644))
	buf.Reset()
	require.ErrorContains(t, inspectCommand(VarStringAPI, "gozero", true, &buf), "both generate")
	require.True(t, json.Valid(buf.Bytes()))
	require.NoDirExists(t, VarStringDir)

	reader, writer := io.Pipe()
	require.NoError(t, reader.Close())
	require.ErrorIs(t, inspectCommand("", "gozero", true, writer), io.ErrClosedPipe)
}

func TestInspectLegacy(t *testing.T) {
	setupReport(t)
	env.Set(t, env.GoctlExperimental, env.ExperimentalOff)
	require.NoError(t, os.WriteFile(VarStringAPI, []byte(apiHasMiddleware), 0644))
	report, err := inspectAPI(VarStringAPI, "goZero", false)
	require.NoError(t, err)
	require.Len(t, report.Routes, 1)
	require.Equal(t, "internal/handler/greetHandler.go", report.Routes[0].HandlerFile)
	require.Equal(t, "internal/logic/greetLogic.go", report.Routes[0].LogicFile)
}

func TestInspectRouteSource(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	root, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll("api/nested", 0755))
	for file, content := range map[string]string{
		"api/demo.api":         "import \"nested/demo.api\"\nservice demo-api {\n @handler Root\n get /root\n}\n",
		"api/nested/demo.api":  "import \"other.api\"\n\nservice demo-api {\n @handler Nested\n get /nested\n}\n",
		"api/nested/other.api": "service demo-api {\n @handler Other\n get /other\n}\n",
	} {
		require.NoError(t, os.WriteFile(file, []byte(content), 0644))
	}
	for _, mode := range []string{env.ExperimentalOn, env.ExperimentalOff} {
		t.Run(mode, func(t *testing.T) {
			env.Set(t, env.GoctlExperimental, mode)
			got, err := inspectAPI("api/demo.api", "gozero", false)
			require.NoError(t, err)
			require.Len(t, got.Routes, 3)
			require.Equal(t, spec.RouteSource{File: filepath.Join(root, "api/nested/demo.api"), Line: 5}, got.Routes[0].Source)
			require.Equal(t, spec.RouteSource{File: filepath.Join(root, "api/nested/other.api"), Line: 3}, got.Routes[1].Source)
			require.Equal(t, spec.RouteSource{File: filepath.Join(root, "api/demo.api"), Line: 4}, got.Routes[2].Source)
		})
	}
}

func TestInspectRouteAnnotations(t *testing.T) {
	const source = `type Event {
 Message string
}
@server (
 jwt: Auth
 signature: true
 sse: false
)
service demo-api {
 @handler Accounts
 get /accounts
}
@server (
 jwtTransition: Staff
 signature: false
 middleware: Audit
 sse: true
)
service demo-api {
 @handler Staff
 get /staff returns (Event)
}
service demo-api {
 @handler Ping
 get /ping
}
`
	file := filepath.Join(t.TempDir(), "auth.api")
	require.NoError(t, os.WriteFile(file, []byte(source), 0644))
	for _, mode := range []string{env.ExperimentalOn, env.ExperimentalOff} {
		t.Run(mode, func(t *testing.T) {
			env.Set(t, env.GoctlExperimental, mode)
			var buf bytes.Buffer
			require.NoError(t, inspectCommand(file, "gozero", true, &buf))
			var report struct{ Routes []map[string]any }
			require.NoError(t, json.Unmarshal(buf.Bytes(), &report))
			require.Len(t, report.Routes, 3)
			accounts, ping, staff := report.Routes[0], report.Routes[1], report.Routes[2]
			require.Equal(t, "Auth", accounts["jwt"])
			require.Equal(t, true, accounts["signature"])
			require.NotContains(t, accounts, "jwtTransition")
			require.NotContains(t, accounts, "sse")
			require.Equal(t, "Staff", staff["jwtTransition"])
			require.Equal(t, true, staff["sse"])
			require.NotContains(t, staff, "signature")
			require.NotContains(t, staff, "jwt")
			require.Equal(t, []any{"Audit"}, staff["middleware"])
			for _, key := range []string{"jwt", "jwtTransition", "signature", "sse"} {
				require.NotContains(t, ping, key)
			}
		})
	}
}

func TestInspectTypes(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.api")
	shared := filepath.Join(dir, "profile.api")
	const source = `import "profile.api"
type Account {
 Owner Profile ` + "`json:\"owner\"`" + `
 Related []Profile
}
service demo-api {
 @handler Save
 post /accounts (Account) returns (Profile)
}
`
	require.NoError(t, os.WriteFile(file, []byte(source), 0644))
	for _, mode := range []string{env.ExperimentalOn, env.ExperimentalOff} {
		t.Run(mode, func(t *testing.T) {
			env.Set(t, env.GoctlExperimental, mode)
			for _, tc := range []struct{ typ, tag string }{
				{"int64", "id,optional"},
				{"int32", "id,optional"},
				{"int32", "accountId,optional"},
			} {
				body := "type Profile {\n Id " + tc.typ + " `json:\"" + tc.tag + "\"`\n}\n"
				require.NoError(t, os.WriteFile(shared, []byte(body), 0644))
				var buf bytes.Buffer
				require.NoError(t, inspectCommand(file, "gozero", true, &buf, "--types"))
				var report struct{ Types json.RawMessage }
				require.NoError(t, json.Unmarshal(buf.Bytes(), &report))
				require.JSONEq(t, fmt.Sprintf(`{
					"Account":[{"name":"Owner","type":"Profile","json":"owner"},{"name":"Related","type":"[]Profile"}],
					"Profile":[{"name":"Id","type":%q,"json":%q}]
				}`, tc.typ, tc.tag), string(report.Types))
			}
		})
	}
}

func TestInspectNestedTypes(t *testing.T) {
	env.Set(t, env.GoctlExperimental, env.ExperimentalOn)
	file := filepath.Join(t.TempDir(), "tree.api")
	const tree = `type Node {
 Next *Node
 Detail {
  Code int64 ` + "`json:\"code\"`" + `
 }
}
service demo-api {
 @handler Root
 get /root returns (Node)
}
`
	require.NoError(t, os.WriteFile(file, []byte(tree), 0644))
	var buf bytes.Buffer
	require.NoError(t, inspectCommand(file, "gozero", true, &buf, "--types"))
	var report struct{ Types json.RawMessage }
	require.NoError(t, json.Unmarshal(buf.Bytes(), &report))
	require.JSONEq(t, `{"Node":[
		{"name":"Next","type":"*Node"},
		{"name":"Detail","type":"struct","fields":[{"name":"Code","type":"int64","json":"code"}]}
	]}`, string(report.Types))
}
