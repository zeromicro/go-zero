package dartgen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/tools/goctl/api/parser"
)

func TestGenLegacyClient(t *testing.T) {
	// The file name differs from the service name on purpose.
	apiFile := filepath.Join(t.TempDir(), "shop.api")
	assert.NoError(t, os.WriteFile(apiFile, []byte(`syntax = "v1"

type Item {
	Name string   `+"`json:\"name\"`"+`
	Tags []string `+"`json:\"tags\"`"+`
}

type ListResp {
	Items []Item `+"`json:\"items\"`"+`
}

service store-api {
	@handler listItemsHandler
	get /items returns (ListResp)

	@handler addItemHandler
	post /items (Item) returns (Item)

	@handler resetHandler
	post /reset
}
`), 0o644))

	api, err := parser.Parse(apiFile)
	assert.NoError(t, err)
	api.Info.Title = "shop"

	dir := t.TempDir() + "/"
	assert.NoError(t, genData(dir+"data/", api, true))
	assert.NoError(t, genApi(dir+"api/", api, true))

	client, err := os.ReadFile(dir + "api/store-api.dart")
	assert.NoError(t, err)
	assert.Contains(t, string(client), "import '../data/store-api.dart';")
	assert.Contains(t, string(client), "Future listItems(")
	assert.Contains(t, string(client), "Future addItem( Item request,")
	assert.Contains(t, string(client), "apiPost('/items',request,")
	assert.Contains(t, string(client), "Future reset(")
	assert.Contains(t, string(client), "apiPost('/reset',null,")

	data, err := os.ReadFile(dir + "data/store-api.dart")
	assert.NoError(t, err)
	assert.Contains(t, string(data), "(m['tags'] as List<dynamic>)?.cast<String>()")
	assert.Contains(t, string(data), "(m['items'] as List<dynamic>)?.map((i) => Item.fromJson(i))?.toList()")
}
