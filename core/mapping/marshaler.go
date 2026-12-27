package mapping

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
)

const (
	emptyTag       = ""
	tagKVSeparator = ":"
)

// Marshal returns a map of fields for a struct or a non-nil pointer to a struct.
// For any other input, Marshal returns a nil map and an error.
//
// optional=another is not implemented, and it's hard to implement and not commonly used.
// support anonymous field, e.g.:
//
//	type Foo struct {
//		Token string `header:"token"`
//	}
//	type FooB struct {
//		Foo
//		Bar string  `json:"bar"`
//	}
//
// Unexported fields are ignored, except for exported members of embedded structs.
// A nil embedded struct pointer is an error unless the field is optional.
func Marshal(val any) (map[string]map[string]any, error) {
	value := reflect.Indirect(reflect.ValueOf(val))
	if value.Kind() != reflect.Struct {
		return nil, errValueNotStruct
	}

	ret := make(map[string]map[string]any)
	if err := processMembers(value, ret, nil); err != nil {
		return nil, err
	}

	return ret, nil
}

// embeddedStruct reports whether v resolves to a struct. An invalid result
// with ok=true means that a pointer in the chain was nil.
func embeddedStruct(v reflect.Value) (reflect.Value, bool) {
	t := v.Type()
	var seen []reflect.Type
	for t.Kind() == reflect.Ptr {
		// Only named pointer types can form recursive pointer chains.
		if t.Name() != "" {
			if slices.Contains(seen, t) {
				return reflect.Value{}, false
			}
			seen = append(seen, t)
		}
		t = t.Elem()
		if v.IsValid() {
			v = v.Elem()
		}
	}

	return v, t.Kind() == reflect.Struct
}

func getTag(field reflect.StructField) (string, bool) {
	tag := string(field.Tag)
	if i := strings.Index(tag, tagKVSeparator); i >= 0 {
		return strings.TrimSpace(tag[:i]), true
	}

	return strings.TrimSpace(tag), false
}

func insertValue(collector map[string]map[string]any, tag string, key string, val any) {
	if m, ok := collector[tag]; ok {
		m[key] = val
	} else {
		collector[tag] = map[string]any{
			key: val,
		}
	}
}

func processMember(field reflect.StructField, value reflect.Value,
	collector map[string]map[string]any, parents []reflect.Value) error {
	// an embedded interface is treated as the value it holds.
	if field.Anonymous && field.IsExported() && value.Kind() == reflect.Interface && !value.IsNil() {
		value = value.Elem()
	}

	var embedded reflect.Value
	var isStruct bool
	if field.Anonymous {
		embedded, isStruct = embeddedStruct(value)
	}

	// the exported fields of an unexported embedded struct are still accessible.
	if !field.IsExported() && !isStruct {
		return nil
	}

	var key string
	var opt *fieldOptions
	var err error
	tag, ok := getTag(field)
	if !ok {
		tag = emptyTag
		key = field.Name
	} else {
		key, opt, err = parseKeyAndOptions(tag, field)
		if err != nil {
			return err
		}
	}

	if isStruct && !embedded.IsValid() {
		if opt != nil && opt.Optional {
			return nil
		}

		return fmt.Errorf("field %q is nil", field.Name)
	}

	if ok {
		if err = validate(field, value, opt); err != nil {
			return err
		}
	}

	if isStruct {
		if slices.Contains(parents, embedded) {
			return fmt.Errorf("cyclic embedded field %q", field.Name)
		}

		return processMembers(embedded, collector, append(parents, embedded))
	}

	val := value.Interface()
	if opt != nil && opt.FromString {
		val = fmt.Sprint(val)
	}

	insertValue(collector, tag, key, val)

	return nil
}

func processMembers(value reflect.Value, collector map[string]map[string]any,
	parents []reflect.Value) error {
	tp := value.Type()
	for i := 0; i < tp.NumField(); i++ {
		if err := processMember(tp.Field(i), value.Field(i), collector, parents); err != nil {
			return err
		}
	}

	return nil
}

func validate(field reflect.StructField, value reflect.Value, opt *fieldOptions) error {
	if opt == nil || !opt.Optional {
		if err := validateOptional(field, value); err != nil {
			return err
		}
	}

	if opt == nil {
		return nil
	}

	if opt.Optional && value.IsZero() {
		return nil
	}

	if !value.CanInterface() && (len(opt.Options) > 0 || opt.Range != nil) {
		return fmt.Errorf("cannot validate unexported field %q", field.Name)
	}

	if len(opt.Options) > 0 {
		if err := validateOptions(value, opt); err != nil {
			return err
		}
	}

	if opt.Range != nil {
		if err := validateRange(value, opt); err != nil {
			return err
		}
	}

	return nil
}

func validateOptional(field reflect.StructField, value reflect.Value) error {
	switch field.Type.Kind() {
	case reflect.Ptr:
		if value.IsNil() {
			return fmt.Errorf("field %q is nil", field.Name)
		}
	case reflect.Slice, reflect.Map:
		if value.IsNil() || value.Len() == 0 {
			return fmt.Errorf("field %q is empty", field.Name)
		}
	}

	return nil
}

func validateOptions(value reflect.Value, opt *fieldOptions) error {
	val := fmt.Sprint(value.Interface())
	if !slices.Contains(opt.Options, val) {
		return fmt.Errorf("field %q not in options", val)
	}

	return nil
}

func validateRange(value reflect.Value, opt *fieldOptions) error {
	var val float64
	switch v := value.Interface().(type) {
	case int:
		val = float64(v)
	case int8:
		val = float64(v)
	case int16:
		val = float64(v)
	case int32:
		val = float64(v)
	case int64:
		val = float64(v)
	case uint:
		val = float64(v)
	case uint8:
		val = float64(v)
	case uint16:
		val = float64(v)
	case uint32:
		val = float64(v)
	case uint64:
		val = float64(v)
	case float32:
		val = float64(v)
	case float64:
		val = v
	default:
		return fmt.Errorf("unknown support type for range %q", value.Type().String())
	}

	// validates [left, right], [left, right), (left, right], (left, right).
	// NaN is not comparable, so it can't be within any range.
	if math.IsNaN(val) ||
		val < opt.Range.left ||
		(!opt.Range.leftInclude && val == opt.Range.left) ||
		val > opt.Range.right ||
		(!opt.Range.rightInclude && val == opt.Range.right) {
		return fmt.Errorf("%v out of range", value.Interface())
	}

	return nil
}
