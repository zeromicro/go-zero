package dartgen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/tools/goctl/api/parser"
)

func TestGenApiMethods(t *testing.T) {
	api, err := parser.ParseContent(`syntax = "v1"

type IdReq {
	Id int ` + "`path:\"id\"`" + `
}

type SaveReq {
	Id   int    ` + "`path:\"id\"`" + `
	Name string ` + "`json:\"name\"`" + `
}

service user-api {
	@handler getUser
	get /users/:id (IdReq)

	@handler addUser
	post /users (SaveReq)

	@handler saveUser
	put /users/:id (SaveReq)

	@handler patchUser
	patch /users/:id (SaveReq)

	@handler deleteUser
	delete /users/:id (IdReq)

	@handler logout
	post /logout

	@handler deleteUsers
	delete /users
}
`)
	assert.NoError(t, err)

	dir := t.TempDir() + "/"
	assert.NoError(t, genApi(dir, api, false))

	client, err := os.ReadFile(filepath.Join(dir, "user-api.dart"))
	assert.NoError(t, err)
	for _, call := range []string{
		`await apiGet("/users/${id}",`,
		`await apiPost("/users",request,`,
		`await apiRequest('PUT', "/users/${id}",request,`,
		`await apiRequest('PATCH', "/users/${id}",request,`,
		`await apiRequest('DELETE', "/users/${id}",request,`,
		`await apiPost("/logout",null,`,
		`await apiRequest('DELETE', "/users",null,`,
	} {
		assert.Contains(t, string(client), call)
	}

	helper, err := os.ReadFile(filepath.Join(dir, "api.dart"))
	assert.NoError(t, err)
	assert.Contains(t, string(helper), "Future apiRequest(String method, String path, dynamic data,")
	assert.Contains(t, string(helper), "client.openUrl(method, ")
}
