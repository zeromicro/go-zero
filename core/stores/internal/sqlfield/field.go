// Package sqlfield defines column discovery shared by the SQL builder and scanner.
package sqlfield

import (
	"database/sql"
	"database/sql/driver"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Tag returns the column name without options, including "-" for ignored fields.
func Tag(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("db"), ",")
	return strings.TrimSpace(name)
}

// Expand reports whether an anonymous field contributes its children as columns.
// Callers pass the field type with one pointer level removed.
func Expand(f reflect.StructField, t reflect.Type, tag string) bool {
	if !f.Anonymous || tag != "" || t.Kind() != reflect.Struct || t == reflect.TypeFor[time.Time]() {
		return false
	}

	// Pointer method sets include value receivers. A model may also inherit
	// Scan or Value by embedding a scalar. Explicit child columns take priority.
	ptr := reflect.PointerTo(t)
	if ptr.Implements(reflect.TypeFor[sql.Scanner]()) || ptr.Implements(reflect.TypeFor[driver.Valuer]()) {
		return hasColumns(t, nil)
	}
	return true
}

func hasColumns(t reflect.Type, parents []reflect.Type) bool {
	if slices.Contains(parents, t) {
		return false
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if tag := Tag(f); tag != "" {
			if tag != "-" && f.IsExported() {
				return true
			}
			continue
		}
		if f.Anonymous {
			ft := f.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct && hasColumns(ft, append(parents, t)) {
				return true
			}
		}
	}
	return false
}
