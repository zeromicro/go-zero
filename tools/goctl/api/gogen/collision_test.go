package gogen

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/config"
	"github.com/zeromicro/go-zero/tools/goctl/util/format"
)

const collisionAPI = `service demo-api {
 @handler GetUser
 get /user
 @handler %s
 get /profile
}
`

func TestHandlerFileCollision(t *testing.T) {
	for _, tc := range []struct{ style, handler, file string }{
		{"gozero", "Getuser", "getuserhandler.go"},
		{"gozero", "GetUserHandler", "getuserhandler.go"},
		{"go_zero", "Get_User", "get_user_handler.go"},
		{"goZero", "Getuser", "getuserHandler.go"},
	} {
		t.Run(tc.style+"/"+tc.handler, func(t *testing.T) {
			setupReport(t)
			VarStringStyle = tc.style
			source := fmt.Sprintf(collisionAPI, tc.handler)
			require.NoError(t, os.WriteFile(VarStringAPI, []byte(source), 0644))
			r := runReport(t)
			require.False(t, r.Success)
			require.Contains(t, r.Error, `"GetUser"`)
			require.Contains(t, r.Error, tc.handler)
			require.Contains(t, r.Error, "internal/handler/"+tc.file)
			if tc.style == "goZero" {
				require.Contains(t, r.Error, "internal/handler/getUserHandler.go")
			}
			require.Empty(t, r.Created)
			require.Empty(t, r.Regenerated)
			require.Empty(t, r.Preserved)
			require.NoDirExists(t, VarStringDir)
			require.NoDirExists(t, tmpDir)
			data, err := os.ReadFile(VarStringAPI)
			require.NoError(t, err)
			require.Equal(t, source, string(data))
		})
	}
}

func TestHandlerFilesRespectStyle(t *testing.T) {
	setupReport(t)
	require.NoError(t, os.WriteFile(VarStringAPI, []byte(fmt.Sprintf(collisionAPI, "Getuser")), 0644))
	r := runReport(t)
	require.True(t, r.Success, r.Error)
	require.Contains(t, r.Created, "internal/handler/get_user_handler.go")
	require.Contains(t, r.Created, "internal/handler/getuser_handler.go")
}

func TestHandlerFilesRespectGroups(t *testing.T) {
	setupReport(t)
	const source = `@server (
 group: public
)
service demo-api {
 @handler GetUser
 get /user
}
@server (
 group: admin
)
service demo-api {
 @handler GetUserHandler
 get /profile
}
`
	require.NoError(t, os.WriteFile(VarStringAPI, []byte(source), 0644))
	r := runReport(t)
	require.True(t, r.Success, r.Error)
	require.Contains(t, r.Created, "internal/handler/public/get_user_handler.go")
	require.Contains(t, r.Created, "internal/handler/admin/get_user_handler.go")

	// Reusing the public group must fail before overwriting existing routes.
	routes := filepath.Join(VarStringDir, "internal/handler/routes.go")
	require.NoError(t, os.WriteFile(routes, []byte("existing routes"), 0644))
	require.NoError(t, os.WriteFile(VarStringAPI, []byte(strings.Replace(source, "group: admin", "group: public", 1)), 0644))
	err := DoGenProject(VarStringAPI, VarStringDir, VarStringStyle, false)
	require.ErrorContains(t, err, "internal/handler/public/get_user_handler.go")
	data, err := os.ReadFile(routes)
	require.NoError(t, err)
	require.Equal(t, "existing routes", string(data))
}

func TestHandlerFilesInvalidStyle(t *testing.T) {
	setupReport(t)
	cfg := &config.Config{NamingFormat: "invalid"}
	out := generator{dir: VarStringDir}
	route := spec.Route{Handler: "GetUser"}
	require.ErrorIs(t, DoGenProject(VarStringAPI, VarStringDir, cfg.NamingFormat, false), format.ErrNamingFormat)
	require.ErrorIs(t, out.genHandler("", "", cfg, spec.Group{}, route), format.ErrNamingFormat)
	require.ErrorIs(t, out.genHandlerTest("", "", cfg, spec.Group{}, route), format.ErrNamingFormat)
	require.NoDirExists(t, VarStringDir)
}
