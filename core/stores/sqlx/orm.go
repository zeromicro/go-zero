package sqlx

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/zeromicro/go-zero/core/mapping"
	"github.com/zeromicro/go-zero/core/stores/internal/sqlfield"
)

var (
	// ErrNotMatchDestination is an error that indicates not matching destination to scan.
	ErrNotMatchDestination = errors.New("not matching destination to scan")
	// ErrNotReadableValue is an error that indicates value is not addressable or interfaceable.
	ErrNotReadableValue = errors.New("value not addressable or interfaceable")
	// ErrNotSettable is an error that indicates the passed in variable is not settable.
	ErrNotSettable = errors.New("passed in variable is not settable")
	// ErrUnsupportedValueType is an error that indicates unsupported unmarshal type.
	ErrUnsupportedValueType = errors.New("unsupported unmarshal type")
)

type rowsScanner interface {
	Columns() ([]string, error)
	Err() error
	Next() bool
	Scan(v ...any) error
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

// structLayout is shared by type. Only immutable index paths are cached;
// column order and scan destinations belong to the current result set.
type structLayout struct {
	fields   [][]int
	columns  map[string][][]int
	folded   map[string][]int
	tagged   bool
	pointers [][]int
	err      error
}

var structLayouts sync.Map // reflect.Type -> *structLayout

func layoutFor(t reflect.Type) *structLayout {
	if cached, ok := structLayouts.Load(t); ok {
		return cached.(*structLayout)
	}

	layout := &structLayout{columns: make(map[string][][]int)}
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
		tag := sqlfield.Tag(f)
		if tag == "-" {
			continue
		}
		path := append(slices.Clip(prefix), i)
		ft := f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		expand := sqlfield.Expand(f, ft, tag)
		if !f.IsExported() && !expand {
			if tag != "" {
				l.err = ErrNotReadableValue
			}
			continue
		}
		if f.Type.Kind() == reflect.Pointer {
			l.pointers = append(l.pointers, path)
		}
		if expand {
			if !l.collect(ft, path, append(parents, t)) {
				return false
			}
			continue
		}

		l.fields = append(l.fields, path)
		if tag != "" {
			l.tagged = true
		} else {
			tag = f.Name
			// PostgreSQL folds unquoted Go field names to lower case.
			// Only use this fallback for an unambiguous untagged name.
			if l.folded == nil {
				l.folded = make(map[string][]int)
			}
			key := strings.ToLower(tag)
			if _, exists := l.folded[key]; exists {
				l.folded[key] = nil
			} else {
				l.folded[key] = path
			}
		}
		l.columns[tag] = append(l.columns[tag], path)
	}
	return true
}

// A rowBinder belongs to one scan. It never shares row addresses across queries.
type rowBinder struct {
	layout *structLayout
	paths  [][]int
	values []any
	err    error
}

func newRowBinder(t reflect.Type, columns []string, strict bool) rowBinder {
	layout := layoutFor(t)
	if layout == nil {
		return rowBinder{err: ErrUnsupportedValueType}
	}
	if (strict && len(columns) < len(layout.fields)) ||
		(!layout.tagged && len(columns) > len(layout.fields)) {
		return rowBinder{err: ErrNotMatchDestination}
	}
	if layout.err != nil {
		return rowBinder{err: layout.err}
	}

	values := make([]any, len(columns))
	paths := layout.fields
	if layout.tagged {
		paths = make([][]int, len(columns))
		// Match repeated names from the right so a single occurrence still
		// targets the last declared field, including in partial queries.
		seen := make(map[string]int)
		for i := len(columns) - 1; i >= 0; i-- {
			name := columns[i]
			matches := layout.columns[name]
			switch len(matches) {
			case 0:
				paths[i] = layout.folded[name]
				if paths[i] == nil {
					values[i] = new(any)
				}
			case 1:
				paths[i] = matches[0]
			default:
				paths[i] = matches[max(0, len(matches)-1-seen[name])]
				seen[name]++
			}
		}
	}

	return rowBinder{layout: layout, paths: paths, values: values}
}

func (b *rowBinder) bind(row reflect.Value) ([]any, error) {
	if b.err != nil {
		return nil, b.err
	}
	// Initialize embedded pointers before traversing their children, even
	// for fields omitted by a partial query.
	for _, path := range b.layout.pointers {
		field := row.FieldByIndex(path)
		if field.IsNil() {
			if !field.CanSet() {
				return nil, ErrNotSettable
			}
			field.Set(reflect.New(field.Type().Elem()))
		}
	}
	positional := !b.layout.tagged
	for i := range b.values {
		if b.paths[i] == nil {
			continue
		}
		field := row.FieldByIndex(b.paths[i])
		// Positional scans target the pointee, tagged scans the field itself.
		if positional {
			value, err := getValueInterface(reflect.Indirect(field))
			if err != nil {
				return nil, err
			}
			b.values[i] = value
		} else {
			b.values[i] = field.Addr().Interface()
		}
	}
	return b.values, nil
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
