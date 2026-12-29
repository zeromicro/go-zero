package sqlx

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/zeromicro/go-zero/core/mapping"
)

const (
	tagIgnore = "-"
	tagName   = "db"
)

var (
	// ErrNotMatchDestination is an error that indicates not matching destination to scan.
	ErrNotMatchDestination = errors.New("not matching destination to scan")
	// ErrNotReadableValue is an error that indicates value is not addressable or interfaceable.
	ErrNotReadableValue = errors.New("value not addressable or interfaceable")
	// ErrNotSettable is an error that indicates the passed in variable is not settable.
	ErrNotSettable = errors.New("passed in variable is not settable")
	// ErrUnexportedEmbeddedPointer is an error that indicates an embedded pointer to an unexported
	// struct type cannot be allocated, so the caller has to allocate it before scanning.
	ErrUnexportedEmbeddedPointer = errors.New("cannot set embedded pointer to unexported struct")
	// ErrUnsupportedValueType is an error that indicates unsupported unmarshal type.
	ErrUnsupportedValueType = errors.New("unsupported unmarshal type")
)

type rowsScanner interface {
	Columns() ([]string, error)
	Err() error
	Next() bool
	Scan(v ...any) error
}

// hasTaggedFields reports whether rt, or any struct type embedded in rt, carries a db tag.
func hasTaggedFields(rt reflect.Type, visited map[reflect.Type]bool) bool {
	if visited[rt] {
		return false
	}
	visited[rt] = true

	for i := 0; i < rt.NumField(); i++ {
		field := rt.Field(i)
		if field.Anonymous && mapping.Deref(field.Type).Kind() == reflect.Struct {
			if hasTaggedFields(mapping.Deref(field.Type), visited) {
				return true
			}

			continue
		}

		if len(parseTagName(field)) > 0 {
			return true
		}
	}

	return false
}

func getTaggedFieldValueMap(v reflect.Value) (map[string]any, error) {
	rt := mapping.Deref(v.Type())
	size := rt.NumField()
	result := make(map[string]any, size)

	for i := 0; i < size; i++ {
		field := rt.Field(i)
		if field.Anonymous && mapping.Deref(field.Type).Kind() == reflect.Struct {
			if !hasTaggedFields(mapping.Deref(field.Type), make(map[reflect.Type]bool)) {
				continue
			}

			child := reflect.Indirect(v).Field(i)
			if child.Kind() == reflect.Ptr && child.IsNil() {
				if !child.CanSet() {
					return nil, fmt.Errorf("%w %v: allocate it before scanning",
						ErrUnexportedEmbeddedPointer, child.Type().Elem())
				}

				child.Set(reflect.New(child.Type().Elem()))
			}

			inner, err := getTaggedFieldValueMap(reflect.Indirect(child))
			if err != nil {
				return nil, err
			}

			for key, val := range inner {
				result[key] = val
			}

			continue
		}

		key := parseTagName(field)
		if len(key) == 0 {
			continue
		}

		valueField := reflect.Indirect(v).Field(i)
		valueData, err := getValueInterface(valueField)
		if err != nil {
			return nil, err
		}

		result[key] = valueData
	}

	return result, nil
}

func getValueInterface(value reflect.Value) (any, error) {
	if !value.CanAddr() || !value.Addr().CanInterface() {
		return nil, ErrNotReadableValue
	}

	if value.Kind() == reflect.Pointer && value.IsNil() {
		value.Set(reflect.New(value.Type().Elem()))
	}

	return value.Addr().Interface(), nil
}

func isScanFailed(err error) bool {
	return err != nil && !errors.Is(err, context.DeadlineExceeded)
}

func mapStructFieldsIntoSlice(v reflect.Value, columns []string, strict bool) ([]any, error) {
	fields := unwrapFields(v)
	if strict && len(columns) < len(fields) {
		return nil, ErrNotMatchDestination
	}

	taggedMap, err := getTaggedFieldValueMap(v)
	if err != nil {
		return nil, err
	}

	values := make([]any, len(columns))
	if len(taggedMap) == 0 {
		if len(fields) < len(values) {
			return nil, ErrNotMatchDestination
		}

		for i := 0; i < len(values); i++ {
			valueField := fields[i]
			valueData, err := getValueInterface(valueField)
			if err != nil {
				return nil, err
			}

			values[i] = valueData
		}
	} else {
		for i, column := range columns {
			if tagged, ok := taggedMap[column]; ok {
				values[i] = tagged
			} else {
				var anonymous any
				values[i] = &anonymous
			}
		}
	}

	return values, nil
}

// structLayout is shared by type. Only immutable index paths are cached;
// column order and scan destinations belong to the current result set.
type structLayout struct {
	fields   [][]int
	tagged   map[string][]int
	pointers [][]int
	fallback bool
}

var structLayouts sync.Map // reflect.Type -> *structLayout

func layoutFor(t reflect.Type) *structLayout {
	if cached, ok := structLayouts.Load(t); ok {
		return cached.(*structLayout)
	}

	layout := &structLayout{tagged: make(map[string][]int)}
	if !layout.collect(t, nil, nil) {
		return nil
	}
	actual, _ := structLayouts.LoadOrStore(t, layout)
	return actual.(*structLayout)
}

// collect visits fields in declaration order so that later tags win and
// embedded pointers are always initialized before their children.
func (l *structLayout) collect(t reflect.Type, prefix []int, parents []reflect.Type) bool {
	// A recursively embedded pointer has no finite list of field paths.
	if slices.Contains(parents, t) {
		return false
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := parseTagName(f)
		// These fields have different visibility rules for tagged and
		// positional scans. Leave them to the general mapper.
		if !f.IsExported() || tag == tagIgnore {
			l.fallback = true
			continue
		}

		path := append(slices.Clip(prefix), i)
		ft := f.Type
		if ft.Kind() == reflect.Ptr {
			ft = ft.Elem()
			if ft.Kind() == reflect.Ptr {
				l.fallback = true
				continue
			}
			l.pointers = append(l.pointers, path)
		}
		if f.Anonymous && ft.Kind() == reflect.Struct {
			if !l.collect(ft, path, append(parents, t)) {
				return false
			}
			continue
		}

		l.fields = append(l.fields, path)
		if tag != "" {
			l.tagged[tag] = path
		}
	}
	return true
}

// A rowBinder belongs to one scan. It never shares row addresses across queries.
type rowBinder struct {
	layout  *structLayout
	paths   [][]int
	values  []any
	columns []string
	strict  bool
}

func newRowBinder(t reflect.Type, columns []string, strict bool) rowBinder {
	layout := layoutFor(t)
	if layout == nil {
		return rowBinder{}
	}
	if layout.fallback || (strict && len(columns) < len(layout.fields)) ||
		(len(layout.tagged) == 0 && len(columns) > len(layout.fields)) {
		return rowBinder{layout: layout, columns: columns, strict: strict}
	}

	values := make([]any, len(columns))
	paths := layout.fields
	if len(layout.tagged) != 0 {
		paths = make([][]int, len(columns))
		for i, name := range columns {
			paths[i] = layout.tagged[name]
			if paths[i] == nil {
				values[i] = new(any)
			}
		}
	}

	return rowBinder{layout: layout, paths: paths, values: values}
}

func (b *rowBinder) bind(row reflect.Value) ([]any, error) {
	if b.layout == nil {
		return nil, ErrUnsupportedValueType
	}
	if b.values == nil {
		return mapStructFieldsIntoSlice(row, b.columns, b.strict)
	}
	// Match unwrapFields even for pointers omitted by a partial query.
	for _, path := range b.layout.pointers {
		field := row.FieldByIndex(path)
		if field.IsNil() {
			field.Set(reflect.New(field.Type().Elem()))
		}
	}
	positional := len(b.layout.tagged) == 0
	for i := range b.values {
		if b.paths[i] == nil {
			continue
		}
		field := row.FieldByIndex(b.paths[i])
		// Positional scans target the pointee, tagged scans the field itself.
		if positional {
			field = reflect.Indirect(field)
		}
		b.values[i] = field.Addr().Interface()
	}
	return b.values, nil
}

func parseTagName(field reflect.StructField) string {
	key := field.Tag.Get(tagName)
	if len(key) == 0 {
		return ""
	}

	options := strings.Split(key, ",")
	return strings.TrimSpace(options[0])
}

func unmarshalRow(v any, scanner rowsScanner, strict bool) error {
	if !scanner.Next() {
		if err := scanner.Err(); err != nil {
			return err
		}
		return ErrNotFound
	}

	rv := reflect.ValueOf(v)
	if err := mapping.ValidatePtr(rv); err != nil {
		return err
	}

	rte := reflect.TypeOf(v).Elem()
	rve := rv.Elem()
	switch rte.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64,
		reflect.String:
		if !rve.CanSet() {
			return ErrNotSettable
		}

		return scanner.Scan(v)
	case reflect.Struct:
		columns, err := scanner.Columns()
		if err != nil {
			return err
		}

		binder := newRowBinder(rte, columns, strict)
		values, err := binder.bind(rve)
		if err != nil {
			return err
		}

		return scanner.Scan(values...)
	default:
		return ErrUnsupportedValueType
	}
}

func unmarshalRows(v any, scanner rowsScanner, strict bool) error {
	rv := reflect.ValueOf(v)
	if err := mapping.ValidatePtr(rv); err != nil {
		return err
	}

	rt := reflect.TypeOf(v)
	rte := rt.Elem()
	rve := rv.Elem()
	if !rve.CanSet() {
		return ErrNotSettable
	}

	switch rte.Kind() {
	case reflect.Slice:
		ptr := rte.Elem().Kind() == reflect.Ptr
		appendFn := func(item reflect.Value) {
			if ptr {
				rve.Set(reflect.Append(rve, item))
			} else {
				rve.Set(reflect.Append(rve, reflect.Indirect(item)))
			}
		}
		fillFn := func(value any) error {
			if err := scanner.Scan(value); err != nil {
				return err
			}

			appendFn(reflect.ValueOf(value))
			return nil
		}

		base := mapping.Deref(rte.Elem())
		switch base.Kind() {
		case reflect.Bool,
			reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
			reflect.Float32, reflect.Float64,
			reflect.String:
			for scanner.Next() {
				value := reflect.New(base)
				if err := fillFn(value.Interface()); err != nil {
					return err
				}
			}
		case reflect.Struct:
			columns, err := scanner.Columns()
			if err != nil {
				return err
			}

			var binder rowBinder
			for scanner.Next() {
				if binder.layout == nil {
					binder = newRowBinder(base, columns, strict)
				}
				value := reflect.New(base)
				values, err := binder.bind(value.Elem())
				if err != nil {
					return err
				}

				if err := scanner.Scan(values...); err != nil {
					return err
				}

				appendFn(value)
			}
		default:
			return ErrUnsupportedValueType
		}

		return scanner.Err()
	default:
		return ErrUnsupportedValueType
	}
}

func unwrapFields(v reflect.Value) []reflect.Value {
	var fields []reflect.Value
	indirect := reflect.Indirect(v)

	for i := 0; i < indirect.NumField(); i++ {
		child := indirect.Field(i)
		if !child.CanSet() {
			continue
		}

		childType := indirect.Type().Field(i)
		if parseTagName(childType) == tagIgnore {
			continue
		}

		if child.Kind() == reflect.Ptr && child.IsNil() {
			child.Set(reflect.New(child.Type().Elem()))
		}

		child = reflect.Indirect(child)
		if child.Kind() == reflect.Struct && childType.Anonymous {
			fields = append(fields, unwrapFields(child)...)
		} else {
			fields = append(fields, child)
		}
	}

	return fields
}
