package tsgen

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRequestTemplate(t *testing.T) {
	// node runs TypeScript files directly since v22.18
	out, err := exec.Command("node", "-p", "!!process.features.typescript").Output()
	if err != nil || strings.TrimSpace(string(out)) != "true" {
		t.Skip("node with TypeScript support is not installed")
	}

	dir := t.TempDir()
	assert.NoError(t, genRequest(dir))

	tests := []struct {
		name string
		call string
		want string
	}{
		{
			name: "get without request",
			call: "get('/ping')",
			want: `GET /ping`,
		},
		{
			name: "get with query parameters",
			call: "get('/search', {q: 'a b&c', page: 0, ids: [1, 2], size: undefined})",
			want: `GET /search?q=a%20b%26c&page=0&ids=1&ids=2`,
		},
		{
			name: "get preserves colons in interpolated path values",
			call: "get('/items/urn:abc', {page: 1})",
			want: `GET /items/urn:abc?page=1`,
		},
		{
			name: "get with headers",
			call: "get('/secure', {}, {'X-Token': 'foo'})",
			want: `GET /secure X-Token=foo`,
		},
		{
			name: "delete without request",
			call: "delete('/items/1')",
			want: `DELETE /items/1`,
		},
		{
			name: "post with body",
			call: "post('/items', {name: 'foo'})",
			want: `POST /items {"name":"foo"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cmd := exec.Command("node", "--no-warnings", "--input-type=module", "-e", `
globalThis.fetch = async (url, init) => {
    // like a browser, this rejects a GET request with a body
    const req = new Request('http://localhost' + url, init);
    const token = req.headers.get('X-Token');
    const body = await req.text();
    console.log(req.method + ' ' + url + (token ? ' X-Token=' + token : '') + (body ? ' ' + body : ''));
    return new Response('{}');
};
const {webapi} = await import('./gocliRequest.ts');
await webapi.`+test.call)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			assert.NoError(t, err, string(out))
			assert.Equal(t, test.want, strings.TrimSpace(string(out)))
		})
	}
}
