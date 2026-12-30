package builder

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

const dbTag = "db"

// RawFieldNames converts a Go struct's exported fields into SQL column names,
// recursively expanding untagged anonymous embedded structs (both value and
// pointer types), skipping unexported fields and fields tagged with `db:"-"`.
// Embedded time.Time and SQL scalar types remain single columns.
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
		// gets us a StructField
		fi := typ.Field(i)
		// get tag name with the tag option, e.g.:
		// `db:"id"`
		// `db:"id,type=char,length=16"`
		// `db:",type=char,length=16"`
		// `db:"-,type=char,length=16"`
		tagv, _, _ := strings.Cut(fi.Tag.Get(dbTag), ",")
		tagv = strings.TrimSpace(tagv)
		if tagv == "-" {
			continue
		}

		if fi.Anonymous && len(tagv) == 0 {
			ft := fi.Type
			if ft.Kind() == reflect.Ptr {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct && !isSQLScalar(ft) {
				out = appendRawFieldNames(out, ft, pg, append(parents, typ))
				continue
			}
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

func isSQLScalar(t reflect.Type) bool {
	if t == reflect.TypeFor[time.Time]() {
		return true
	}

	// The pointer method set includes methods with value receivers.
	if !implementsSQLScalar(reflect.PointerTo(t)) {
		return false
	}

	// A model can inherit Scan or Value from an embedded column. Keep
	// expanding it so that sibling columns and explicit tags are preserved.
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.Anonymous || (t.NumField() == 1 && f.Tag.Get(dbTag) == "") {
			continue
		}
		if implementsSQLScalar(f.Type) || implementsSQLScalar(reflect.PointerTo(f.Type)) {
			return false
		}
	}
	return true
}

func implementsSQLScalar(t reflect.Type) bool {
	return t.Implements(reflect.TypeFor[sql.Scanner]()) ||
		t.Implements(reflect.TypeFor[driver.Valuer]())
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
