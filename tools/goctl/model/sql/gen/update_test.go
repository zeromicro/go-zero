package gen

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/tools/goctl/model/sql/parser"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
	"github.com/zeromicro/go-zero/tools/goctl/util/stringx"
)

func TestGenUpdate_UniqueCacheKeys(t *testing.T) {
	// use the builtin templates, not the ones in the user's goctl home
	pathx.RegisterGoctlHome(t.TempDir())
	t.Cleanup(func() { pathx.RegisterGoctlHome("") })

	id := &parser.Field{Name: stringx.From("id"), DataType: "int64"}
	class := &parser.Field{Name: stringx.From("class"), DataType: "string"}
	name := &parser.Field{Name: stringx.From("name"), DataType: "string"}
	table := Table{
		Table: parser.Table{
			Name:       stringx.From("student"),
			PrimaryKey: parser.Primary{Field: *id, AutoIncrement: true},
			UniqueIndex: map[string][]*parser.Field{
				"class_name_unique": {class, name},
			},
			Fields: []*parser.Field{id, class, name},
		},
		ContainsUniqueCacheKey: true,
	}
	table.PrimaryCacheKey, table.UniqueCacheKey = genCacheKeys("cache", table.Table)

	code, _, err := genUpdate(table, true, false)
	assert.NoError(t, err)
	assert.Contains(t, code, `studentClassNameKey := fmt.Sprintf("%s%v:%v", cacheStudentClassNamePrefix, data.Class, data.Name)`)
	assert.Contains(t, code, `newStudentClassNameKey := fmt.Sprintf("%s%v:%v", cacheStudentClassNamePrefix, newData.Class, newData.Name)`)
	assert.Contains(t, code, "}, newStudentClassNameKey, studentClassNameKey, studentIdKey)")
}
