package gogen

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
)

func inspectCommand(file, style string, asJSON bool, out io.Writer, typeName ...string) error {
	cmd := &cobra.Command{}
	cmd.Flags().String("api", file, "")
	cmd.Flags().String("style", style, "")
	cmd.Flags().Bool("json", asJSON, "")
	if len(typeName) > 0 {
		cmd.Flags().String("type", "", "")
		if err := cmd.Flags().Set("type", typeName[0]); err != nil {
			return err
		}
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
	report, err := inspectAPI(VarStringAPI, "goZero")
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
			got, err := inspectAPI("api/demo.api", "gozero")
			require.NoError(t, err)
			require.Len(t, got.Routes, 3)
			require.Equal(t, spec.RouteSource{File: filepath.Join(root, "api/nested/demo.api"), Line: 5}, got.Routes[0].Source)
			require.Equal(t, spec.RouteSource{File: filepath.Join(root, "api/nested/other.api"), Line: 3}, got.Routes[1].Source)
			require.Equal(t, spec.RouteSource{File: filepath.Join(root, "api/demo.api"), Line: 4}, got.Routes[2].Source)
		})
	}
}

func TestInspectType(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "service.api")
	files := map[string]string{
		"service.api": "import \"types.api\"\nservice demo-api {\n @handler Create\n post /orders (CreateReq)\n}\n",
		"types.api": `import "common.api"
type (
	CreateReq {
		Base
		Items []Item ` + "`json:\"items,optional\"`" + `
		Count int ` + "`json:\"count,range=[1:100]\"`" + `
		Meta map[string]string
		Owner *Item
	}
	Empty {}
)
`,
		"common.api":    "type Base {\n Id int64\n}\ntype Item {\n Name string\n}\n",
		"unrelated.api": "type CreateReq {\n Other bool\n}\n",
	}
	for name, data := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(data), 0644))
	}
	for _, mode := range []string{env.ExperimentalOn, env.ExperimentalOff} {
		t.Run(mode, func(t *testing.T) {
			env.Set(t, env.GoctlExperimental, mode)
			var buf bytes.Buffer
			require.NoError(t, inspectCommand(file, "gozero", true, &buf, "CreateReq"))
			require.JSONEq(t, `{"name":"CreateReq","fields":[
				{"name":"","type":"Base","tag":""},
				{"name":"Items","type":"[]Item","tag":"json:\"items,optional\""},
				{"name":"Count","type":"int","tag":"json:\"count,range=[1:100]\""},
				{"name":"Meta","type":"map[string]string","tag":""},
				{"name":"Owner","type":"*Item","tag":""}
			]}`, buf.String())
			buf.Reset()
			require.NoError(t, inspectCommand(file, "gozero", false, &buf, "Item"))
			require.Contains(t, buf.String(), "Name")
			require.Contains(t, buf.String(), "string")
			buf.Reset()
			require.NoError(t, inspectCommand(filepath.Join(dir, "types.api"), "gozero", true, &buf, "Empty"))
			require.JSONEq(t, `{"name":"Empty","fields":[]}`, buf.String())
			require.ErrorContains(t, inspectCommand(file, "", false, io.Discard, "item"), "not found")
			require.ErrorContains(t, inspectCommand(file, "", false, io.Discard, ""), "missing type name")
			require.ErrorContains(t, inspectCommand(filepath.Join(dir, "missing.api"), "", false, io.Discard, "Item"), "missing.api")
		})
	}
	for name, data := range files {
		got, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		require.Equal(t, data, string(got))
	}
}
