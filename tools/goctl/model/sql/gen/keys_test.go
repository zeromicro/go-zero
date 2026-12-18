package gen

import (
	"go/token"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/tools/goctl/model/sql/parser"
	"github.com/zeromicro/go-zero/tools/goctl/util/stringx"
)

func TestGenCacheKeys(t *testing.T) {
	primaryField := &parser.Field{
		Name:       stringx.From("id"),
		DataType:   "int64",
		Comment:    "自增id",
		SeqInIndex: 1,
	}
	mobileField := &parser.Field{
		Name:       stringx.From("mobile"),
		DataType:   "string",
		Comment:    "手机号",
		SeqInIndex: 1,
	}
	classField := &parser.Field{
		Name:       stringx.From("class"),
		DataType:   "string",
		Comment:    "班级",
		SeqInIndex: 1,
	}
	nameField := &parser.Field{
		Name:       stringx.From("name"),
		DataType:   "string",
		Comment:    "姓名",
		SeqInIndex: 2,
	}
	primariCacheKey, uniqueCacheKey := genCacheKeys("cache", parser.Table{
		Name: stringx.From("user"),
		Db:   stringx.From("go_zero"),
		PrimaryKey: parser.Primary{
			Field:         *primaryField,
			AutoIncrement: true,
		},
		UniqueIndex: map[string][]*parser.Field{
			"mobile_unique": {
				mobileField,
			},
			"class_name_unique": {
				classField,
				nameField,
			},
		},
		Fields: []*parser.Field{
			primaryField,
			mobileField,
			classField,
			nameField,
			{
				Name:     stringx.From("createTime"),
				DataType: "time.Time",
				Comment:  "创建时间",
			},
			{
				Name:     stringx.From("updateTime"),
				DataType: "time.Time",
				Comment:  "更新时间",
			},
		},
	})

	t.Run("primaryCacheKey", func(t *testing.T) {
		assert.Equal(t, true, func() bool {
			return cacheKeyEqual(primariCacheKey, Key{
				VarLeft:           "cacheGoZeroUserIdPrefix",
				VarRight:          `"cache:goZero:user:id:"`,
				VarExpression:     `cacheGoZeroUserIdPrefix = "cache:goZero:user:id:"`,
				KeyLeft:           "goZeroUserIdKey",
				KeyRight:          `fmt.Sprintf("%s%v", cacheGoZeroUserIdPrefix, id)`,
				DataKeyRight:      `fmt.Sprintf("%s%v", cacheGoZeroUserIdPrefix, data.Id)`,
				KeyExpression:     `goZeroUserIdKey := fmt.Sprintf("%s%v", cacheGoZeroUserIdPrefix, id)`,
				DataKeyExpression: `goZeroUserIdKey := fmt.Sprintf("%s%v", cacheGoZeroUserIdPrefix, data.Id)`,
				FieldNameJoin:     []string{"id"},
			})
		}())
	})

	t.Run("uniqueCacheKey", func(t *testing.T) {
		assert.Equal(t, true, func() bool {
			expected := []Key{
				{
					VarLeft:           "cacheGoZeroUserClassNamePrefix",
					VarRight:          `"cache:goZero:user:class:name:"`,
					VarExpression:     `cacheGoZeroUserClassNamePrefix = "cache:goZero:user:class:name:"`,
					KeyLeft:           "goZeroUserClassNameKey",
					KeyRight:          `fmt.Sprintf("%s%v:%v", cacheGoZeroUserClassNamePrefix, class, name)`,
					DataKeyRight:      `fmt.Sprintf("%s%v:%v", cacheGoZeroUserClassNamePrefix, data.Class, data.Name)`,
					KeyExpression:     `goZeroUserClassNameKey := fmt.Sprintf("%s%v:%v", cacheGoZeroUserClassNamePrefix, class, name)`,
					DataKeyExpression: `goZeroUserClassNameKey := fmt.Sprintf("%s%v:%v", cacheGoZeroUserClassNamePrefix, data.Class, data.Name)`,
					FieldNameJoin:     []string{"class", "name"},
				},
				{
					VarLeft:           "cacheGoZeroUserMobilePrefix",
					VarRight:          `"cache:goZero:user:mobile:"`,
					VarExpression:     `cacheGoZeroUserMobilePrefix = "cache:goZero:user:mobile:"`,
					KeyLeft:           "goZeroUserMobileKey",
					KeyRight:          `fmt.Sprintf("%s%v", cacheGoZeroUserMobilePrefix, mobile)`,
					DataKeyRight:      `fmt.Sprintf("%s%v", cacheGoZeroUserMobilePrefix, data.Mobile)`,
					KeyExpression:     `goZeroUserMobileKey := fmt.Sprintf("%s%v", cacheGoZeroUserMobilePrefix, mobile)`,
					DataKeyExpression: `goZeroUserMobileKey := fmt.Sprintf("%s%v", cacheGoZeroUserMobilePrefix, data.Mobile)`,
					FieldNameJoin:     []string{"mobile"},
				},
			}
			sort.Slice(uniqueCacheKey, func(i, j int) bool {
				return uniqueCacheKey[i].VarLeft < uniqueCacheKey[j].VarLeft
			})

			if len(expected) != len(uniqueCacheKey) {
				return false
			}

			for index, each := range uniqueCacheKey {
				expecting := expected[index]
				if !cacheKeyEqual(expecting, each) {
					return false
				}
			}

			return true
		}())
	})
	t.Run("no database name", func(t *testing.T) {
		primariCacheKey, _ = genCacheKeys("cache", parser.Table{
			Name: stringx.From("user"),
			Db:   stringx.From(""),
			PrimaryKey: parser.Primary{
				Field:         *primaryField,
				AutoIncrement: true,
			},
			UniqueIndex: map[string][]*parser.Field{
				"mobile_unique": {
					mobileField,
				},
				"class_name_unique": {
					classField,
					nameField,
				},
			},
			Fields: []*parser.Field{
				primaryField,
				mobileField,
				classField,
				nameField,
				{
					Name:     stringx.From("createTime"),
					DataType: "time.Time",
					Comment:  "创建时间",
				},
				{
					Name:     stringx.From("updateTime"),
					DataType: "time.Time",
					Comment:  "更新时间",
				},
			},
		})

		assert.Equal(t, true, func() bool {
			return cacheKeyEqual(primariCacheKey, Key{
				VarLeft:           "cacheUserIdPrefix",
				VarRight:          `"cache:user:id:"`,
				VarExpression:     `cacheUserIdPrefix = "cache:user:id:"`,
				KeyLeft:           "userIdKey",
				KeyRight:          `fmt.Sprintf("%s%v", cacheUserIdPrefix, id)`,
				DataKeyRight:      `fmt.Sprintf("%s%v", cacheUserIdPrefix, data.Id)`,
				KeyExpression:     `userIdKey := fmt.Sprintf("%s%v", cacheUserIdPrefix, id)`,
				DataKeyExpression: `userIdKey := fmt.Sprintf("%s%v", cacheUserIdPrefix, data.Id)`,
				FieldNameJoin:     []string{"id"},
			})
		}())
	})
	t.Run("partial unique index with different predicates", func(t *testing.T) {
		emailField := &parser.Field{
			Name:       stringx.From("email"),
			DataType:   "string",
			Comment:    "邮箱",
			SeqInIndex: 1,
		}
		_, uniqueKeys := genCacheKeys("cache", parser.Table{
			Name: stringx.From("user"),
			Db:   stringx.From("go_zero"),
			PrimaryKey: parser.Primary{
				Field:         *primaryField,
				AutoIncrement: true,
			},
			UniqueIndex: map[string][]*parser.Field{
				"idx_active_email":  {emailField},
				"idx_deleted_email": {emailField},
			},
			UniqueIndexPredicate: map[string]string{
				"idx_active_email":  "status = 1",
				"idx_deleted_email": "deleted_at IS NULL",
			},
			Fields: []*parser.Field{
				primaryField,
				emailField,
			},
		})

		// Same column set → different cache key variable names, disambiguated by the
		// CamelCase index name suffix.
		// Both Go variable names and Redis key prefix values must differ.
		assert.Equal(t, 2, len(uniqueKeys))
		assert.NotEqual(t, uniqueKeys[0].VarLeft, uniqueKeys[1].VarLeft,
			"partial indexes with different predicates must have different cache keys")
		assert.NotEqual(t, uniqueKeys[0].KeyLeft, uniqueKeys[1].KeyLeft)
		assert.NotEqual(t, uniqueKeys[0].VarRight, uniqueKeys[1].VarRight,
			"partial indexes with different predicates must have different Redis key prefixes")
		assert.Contains(t, uniqueKeys[0].VarLeft, "IdxActiveEmail")
		assert.Contains(t, uniqueKeys[0].KeyLeft, "IdxActiveEmail")
		assert.Contains(t, uniqueKeys[0].VarRight, "IdxActiveEmail")
		assert.Contains(t, uniqueKeys[1].VarLeft, "IdxDeletedEmail")
		assert.Contains(t, uniqueKeys[1].KeyLeft, "IdxDeletedEmail")
		assert.Contains(t, uniqueKeys[1].VarRight, "IdxDeletedEmail")
		assert.NotEmpty(t, uniqueKeys[0].Predicate)
		assert.NotEmpty(t, uniqueKeys[1].Predicate)
	})
	t.Run("partial unique index backward compatible", func(t *testing.T) {
		emailField := &parser.Field{
			Name:       stringx.From("email"),
			DataType:   "string",
			Comment:    "邮箱",
			SeqInIndex: 1,
		}
		_, uniqueKeys := genCacheKeys("cache", parser.Table{
			Name: stringx.From("user"),
			Db:   stringx.From("go_zero"),
			PrimaryKey: parser.Primary{
				Field:         *primaryField,
				AutoIncrement: true,
			},
			UniqueIndex: map[string][]*parser.Field{
				"email_unique": {emailField},
			},
			UniqueIndexPredicate: map[string]string{},
			Fields: []*parser.Field{
				primaryField,
				emailField,
			},
		})

		// No predicate → no suffix → same as original cache key name
		assert.Equal(t, 1, len(uniqueKeys))
		assert.Equal(t, "cacheGoZeroUserEmailPrefix", uniqueKeys[0].VarLeft)
		assert.Equal(t, "goZeroUserEmailKey", uniqueKeys[0].KeyLeft)
	})
	t.Run("single partial index keeps plain cache key names", func(t *testing.T) {
		emailField := &parser.Field{
			Name:       stringx.From("email"),
			DataType:   "string",
			Comment:    "邮箱",
			SeqInIndex: 1,
		}
		_, uniqueKeys := genCacheKeys("cache", parser.Table{
			Name: stringx.From("user"),
			Db:   stringx.From("go_zero"),
			PrimaryKey: parser.Primary{
				Field:         *primaryField,
				AutoIncrement: true,
			},
			UniqueIndex: map[string][]*parser.Field{
				"idx_active_email": {emailField},
			},
			UniqueIndexPredicate: map[string]string{
				"idx_active_email": "(status = 1)",
			},
			Fields: []*parser.Field{
				primaryField,
				emailField,
			},
		})

		// The index-name suffix is reserved for colliding column sets, so a lone
		// partial index yields the same identifiers as a regular unique index.
		assert.Equal(t, 1, len(uniqueKeys))
		assert.Equal(t, "cacheGoZeroUserEmailPrefix", uniqueKeys[0].VarLeft)
		assert.Equal(t, "goZeroUserEmailKey", uniqueKeys[0].KeyLeft)
		assert.Equal(t, `"cache:goZero:user:email:"`, uniqueKeys[0].VarRight)
		assert.Empty(t, uniqueKeys[0].Suffix)
		assert.Equal(t, "(status = 1)", uniqueKeys[0].Predicate)
	})
	t.Run("colliding indexes with special characters in their names", func(t *testing.T) {
		emailField := &parser.Field{
			Name:       stringx.From("email"),
			DataType:   "string",
			Comment:    "邮箱",
			SeqInIndex: 1,
		}
		_, uniqueKeys := genCacheKeys("cache", parser.Table{
			Name: stringx.From("user"),
			Db:   stringx.From("go_zero"),
			PrimaryKey: parser.Primary{
				Field:         *primaryField,
				AutoIncrement: true,
			},
			UniqueIndex: map[string][]*parser.Field{
				"idx-active.email":  {emailField},
				"idx_deleted_email": {emailField},
			},
			UniqueIndexPredicate: map[string]string{},
			Fields: []*parser.Field{
				primaryField,
				emailField,
			},
		})

		// Quoted PostgreSQL identifiers may contain any character, and colliding
		// indexes without predicates need disambiguation just like partial ones;
		// the suffix must still be a valid Go identifier fragment.
		assert.Equal(t, 2, len(uniqueKeys))
		assert.ElementsMatch(t, []string{"IdxActiveEmail", "IdxDeletedEmail"},
			[]string{uniqueKeys[0].Suffix, uniqueKeys[1].Suffix})
		for _, key := range uniqueKeys {
			assert.True(t, token.IsIdentifier(key.VarLeft), key.VarLeft)
			assert.True(t, token.IsIdentifier(key.KeyLeft), key.KeyLeft)
		}
	})
}

func cacheKeyEqual(k1, k2 Key) bool {
	k1Join := k1.FieldNameJoin
	k2Join := k2.FieldNameJoin
	sort.Strings(k1Join)
	sort.Strings(k2Join)
	if len(k1Join) != len(k2Join) {
		return false
	}

	for index, each := range k1Join {
		k2Item := k2Join[index]
		if each != k2Item {
			return false
		}
	}

	return k1.VarLeft == k2.VarLeft &&
		k1.VarRight == k2.VarRight &&
		k1.VarExpression == k2.VarExpression &&
		k1.KeyLeft == k2.KeyLeft &&
		k1.KeyRight == k2.KeyRight &&
		k1.DataKeyRight == k2.DataKeyRight &&
		k1.DataKeyExpression == k2.DataKeyExpression &&
		k1.KeyExpression == k2.KeyExpression &&
		k1.Predicate == k2.Predicate &&
		k1.Suffix == k2.Suffix
}
