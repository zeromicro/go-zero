package gen

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/zeromicro/go-zero/tools/goctl/model/sql/parser"
	"github.com/zeromicro/go-zero/tools/goctl/util"
	"github.com/zeromicro/go-zero/tools/goctl/util/stringx"
)

// Key describes cache key
type Key struct {
	// VarLeft describes the variable of cache key expression which likes cacheUserIdPrefix
	VarLeft string
	// VarRight describes the value of cache key expression which likes "cache:user:id:"
	VarRight string
	// VarExpression describes the cache key expression which likes cacheUserIdPrefix = "cache:user:id:"
	VarExpression string
	// KeyLeft describes the variable of key definition expression which likes userKey
	KeyLeft string
	// KeyRight describes the value of key definition expression which likes fmt.Sprintf("%s%v", cacheUserPrefix, user)
	KeyRight string
	// DataKeyRight describes data key likes fmt.Sprintf("%s%v", cacheUserPrefix, data.User)
	DataKeyRight string
	// KeyExpression describes key expression likes userKey := fmt.Sprintf("%s%v", cacheUserPrefix, user)
	KeyExpression string
	// DataKeyExpression describes data key expression likes userKey := fmt.Sprintf("%s%v", cacheUserPrefix, data.User)
	DataKeyExpression string
	// FieldNameJoin describes the filed slice of table
	FieldNameJoin Join
	// Fields describes the fields of table
	Fields []*parser.Field
	// Predicate describes the partial index WHERE clause, e.g. "status = 1 AND deleted_at IS NULL"
	Predicate string
	// Suffix describes the CamelCase index name appended to generated identifiers
	// when several unique indexes share the same column set, empty otherwise
	Suffix string
}

// Join describes an alias of string slice
type Join []string

func genCacheKeys(prefix string, table parser.Table) (Key, []Key) {
	primaryKey := genCacheKey(prefix, table.Db, table.Name, []*parser.Field{&table.PrimaryKey.Field}, "")

	// Unique indexes sharing the same column set (e.g. partial indexes with different
	// WHERE clauses) would otherwise produce identical Go identifiers, so they are
	// disambiguated with an index-name suffix, both here and in the FindOneByXxx method names.
	nameCount := make(map[string]int, len(table.UniqueIndex))
	for _, fields := range table.UniqueIndex {
		nameCount[columnSetKey(fields)]++
	}

	uniqueKey := make([]Key, 0, len(table.UniqueIndex))
	for indexName, fields := range table.UniqueIndex {
		var suffix string
		if nameCount[columnSetKey(fields)] > 1 {
			suffix = indexSuffix(indexName)
		}
		key := genCacheKey(prefix, table.Db, table.Name, fields, suffix)
		key.Predicate = table.UniqueIndexPredicate[indexName]
		uniqueKey = append(uniqueKey, key)
	}
	slices.SortFunc(uniqueKey, func(a, b Key) int {
		return cmp.Compare(a.VarLeft, b.VarLeft)
	})

	return primaryKey, uniqueKey
}

// columnSetKey identifies the columns a unique index is built on, which is what the
// generated FindOneByXxx method names and cache key identifiers are derived from.
func columnSetKey(fields []*parser.Field) string {
	names := make([]string, 0, len(fields))
	for _, each := range fields {
		names = append(names, each.Name.Source())
	}
	return strings.Join(names, ",")
}

// indexSuffix converts an index name into a Go identifier suffix. Characters other than
// letters, digits and underscores are replaced with underscores so that quoted PostgreSQL
// identifiers such as "idx-active-email" still yield a valid identifier.
func indexSuffix(indexName string) string {
	sanitized := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return '_'
	}, indexName)
	return stringx.From(sanitized).ToCamel()
}

func genCacheKey(prefix string, db, table stringx.String, in []*parser.Field, suffix string) Key {
	var (
		varLeftJoin, varRightJoin, fieldNameJoin Join
		varLeft, varRight, varExpression         string

		keyLeftJoin, keyRightJoin, keyRightArgJoin, dataRightJoin         Join
		keyLeft, keyRight, dataKeyRight, keyExpression, dataKeyExpression string
	)

	dbName, tableName := util.SafeString(db.Source()), util.SafeString(table.Source())
	if len(dbName) > 0 {
		varLeftJoin = append(varLeftJoin, prefix, dbName, tableName)
		varRightJoin = append(varRightJoin, prefix, dbName, tableName)
		keyLeftJoin = append(keyLeftJoin, dbName, tableName)
	} else {
		varLeftJoin = append(varLeftJoin, prefix, tableName)
		varRightJoin = append(varRightJoin, prefix, tableName)
		keyLeftJoin = append(keyLeftJoin, tableName)
	}

	for _, each := range in {
		varLeftJoin = append(varLeftJoin, each.Name.Source())
		varRightJoin = append(varRightJoin, each.Name.Source())
		keyLeftJoin = append(keyLeftJoin, each.Name.Source())
		keyRightJoin = append(keyRightJoin, util.EscapeGolangKeyword(stringx.From(each.Name.ToCamel()).Untitle()))
		keyRightArgJoin = append(keyRightArgJoin, "%v")
		dataRightJoin = append(dataRightJoin, "data."+each.Name.ToCamel())
		fieldNameJoin = append(fieldNameJoin, each.Name.Source())
	}
	varLeftJoin = append(varLeftJoin, "prefix")
	keyLeftJoin = append(keyLeftJoin, "key")

	varLeft = util.SafeString(varLeftJoin.Camel().With("").Untitle())
	keyLeft = util.SafeString(keyLeftJoin.Camel().With("").Untitle())

	// Append the index-name suffix to both the Go variable names (varLeft/keyLeft)
	// and the Redis key prefix value (varRight).
	suffixPart := ""
	if suffix != "" {
		suffixPart = suffix + ":"
		varLeft += suffix
		keyLeft += suffix
	}

	varRight = fmt.Sprintf(`"%s"`, varRightJoin.Camel().Untitle().With(":").Source()+":"+suffixPart)
	varExpression = fmt.Sprintf(`%s = %s`, varLeft, varRight)

	keyRight = fmt.Sprintf(`fmt.Sprintf("%s%s", %s, %s)`, "%s", keyRightArgJoin.With(":").Source(), varLeft, keyRightJoin.With(", ").Source())
	dataKeyRight = fmt.Sprintf(`fmt.Sprintf("%s%s", %s, %s)`, "%s", keyRightArgJoin.With(":").Source(), varLeft, dataRightJoin.With(", ").Source())
	keyExpression = fmt.Sprintf("%s := %s", keyLeft, keyRight)
	dataKeyExpression = fmt.Sprintf("%s := %s", keyLeft, dataKeyRight)

	return Key{
		VarLeft:           varLeft,
		VarRight:          varRight,
		VarExpression:     varExpression,
		KeyLeft:           keyLeft,
		KeyRight:          keyRight,
		DataKeyRight:      dataKeyRight,
		KeyExpression:     keyExpression,
		DataKeyExpression: dataKeyExpression,
		Fields:            in,
		FieldNameJoin:     fieldNameJoin,
		Suffix:            suffix,
	}
}

// Title convert items into Title and return
func (j Join) Title() Join {
	var join Join
	for _, each := range j {
		join = append(join, stringx.From(each).Title())
	}

	return join
}

// Camel convert items into Camel and return
func (j Join) Camel() Join {
	var join Join
	for _, each := range j {
		join = append(join, stringx.From(each).ToCamel())
	}
	return join
}

// Snake convert items into Snake and return
func (j Join) Snake() Join {
	var join Join
	for _, each := range j {
		join = append(join, stringx.From(each).ToSnake())
	}

	return join
}

// Untitle converts items into Untitle and return
func (j Join) Untitle() Join {
	var join Join
	for _, each := range j {
		join = append(join, stringx.From(each).Untitle())
	}

	return join
}

// Upper convert items into Upper and return
func (j Join) Upper() Join {
	var join Join
	for _, each := range j {
		join = append(join, stringx.From(each).Upper())
	}

	return join
}

// Lower convert items into Lower and return
func (j Join) Lower() Join {
	var join Join
	for _, each := range j {
		join = append(join, stringx.From(each).Lower())
	}

	return join
}

// With convert items into With and return
func (j Join) With(sep string) stringx.String {
	return stringx.From(strings.Join(j, sep))
}
