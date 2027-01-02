package builder

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/zeromicro/go-zero/core/stores/internal/sqlfield"
)

// RawFieldNames converts a Go struct's exported fields into SQL column names,
// recursively expanding untagged anonymous embedded structs (both value and
// pointer types), skipping unexported fields and fields tagged with `db:"-"`.
// Embedded time.Time values occupy one column. Embedded sql.Scanner and
// driver.Valuer types also occupy one column unless they contain explicitly
// named db columns. Tag the embedding itself to force a single column.
// When postgreSql is true, column names are returned without backticks.
func RawFieldNames(in any, postgreSql ...bool) []string {
	v := reflect.ValueOf(in)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}

	var pg bool
	if len(postgreSql) > 0 {
		pg = postgreSql[0]
	}

	// we only accept structs
	if v.Kind() != reflect.Struct {
		panic(fmt.Errorf("ToMap only accepts structs; got %T", v))
	}

	typ := v.Type()
	out := make([]string, 0, typ.NumField())
	return appendRawFieldNames(out, typ, pg, nil)
}

func appendRawFieldNames(out []string, typ reflect.Type, pg bool, parents []reflect.Type) []string {
	if slices.Contains(parents, typ) {
		return out
	}

	for i := 0; i < typ.NumField(); i++ {
		fi := typ.Field(i)
		tagv := sqlfield.Tag(fi)
		if tagv == "-" {
			continue
		}

		ft := fi.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if sqlfield.Expand(fi, ft, tagv) {
			out = appendRawFieldNames(out, ft, pg, append(parents, typ))
			continue
		}

		if !fi.IsExported() {
			continue
		}

		if len(tagv) == 0 {
			tagv = fi.Name
		}
		if pg {
			out = append(out, tagv)
		} else {
			out = append(out, fmt.Sprintf("`%s`", tagv))
		}
	}

	return out
}

// PostgreSqlJoin concatenates the given elements into a string.
func PostgreSqlJoin(elems []string) string {
	b := new(strings.Builder)
	for index, e := range elems {
		b.WriteString(fmt.Sprintf("%s = $%d, ", e, index+2))
	}

	if b.Len() == 0 {
		return b.String()
	}

	return b.String()[0 : b.Len()-2]
}
