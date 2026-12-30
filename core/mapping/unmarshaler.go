package mapping

import (
	"encoding"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zeromicro/go-zero/core/jsonx"
	"github.com/zeromicro/go-zero/core/lang"
	"github.com/zeromicro/go-zero/core/proc"
)

const (
	defaultKeyName   = "key"
	delimiter        = '.'
	ignoreKey        = "-"
	numberTypeString = "number"
)

type customUnmarshalerKind uint8

const (
	customUnmarshalerNone customUnmarshalerKind = iota
	customUnmarshalerJson
	customUnmarshalerText
)

var (
	keyUnmarshaler      = NewUnmarshaler(defaultKeyName)
	durationType        = reflect.TypeOf(time.Duration(0))
	jsonUnmarshalerType = reflect.TypeFor[json.Unmarshaler]()
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
	cacheKeys           = make(map[string][]string)
	cacheKeysLock       sync.Mutex
	defaultCache        = make(map[sliceDefaultKey]any)
	defaultCacheLock    sync.Mutex
	emptyMap            = map[string]any{}
	emptyValue          = reflect.ValueOf(lang.Placeholder)
)

type (
	sliceDefaultKey struct {
		elemType reflect.Type
		value    string
	}

	// Unmarshaler is used to unmarshal with the given tag key.
	Unmarshaler struct {
		key  string
		opts unmarshalOptions
	}

	// UnmarshalOption defines the method to customize an Unmarshaler.
	UnmarshalOption func(*unmarshalOptions)

	unmarshalOptions struct {
		fillDefault  bool
		fromArray    bool
		fromString   bool
		opaqueKeys   bool
		canonicalKey func(key string) string
	}
)

// NewUnmarshaler returns an Unmarshaler.
func NewUnmarshaler(key string, opts ...UnmarshalOption) *Unmarshaler {
	unmarshaler := Unmarshaler{
		key: key,
	}

	for _, opt := range opts {
		opt(&unmarshaler.opts)
	}

	return &unmarshaler
}

// UnmarshalKey unmarshals m into v with the tag key.
func UnmarshalKey(m map[string]any, v any) error {
	return keyUnmarshaler.Unmarshal(m, v)
}

// Unmarshal unmarshals m into v.
func (u *Unmarshaler) Unmarshal(i, v any) error {
	return u.unmarshal(i, v, "")
}

// UnmarshalValuer unmarshals m into v.
func (u *Unmarshaler) UnmarshalValuer(m Valuer, v any) error {
	return u.unmarshalValuer(simpleValuer{current: m}, v, "")
}

func (u *Unmarshaler) fillMap(fieldType reflect.Type, value reflect.Value,
	mapValue any, fullName string) error {
	if !value.CanSet() {
		return errValueNotSettable
	}

	fieldKeyType := fieldType.Key()
	fieldElemType := fieldType.Elem()
	targetValue, err := u.generateMap(fieldKeyType, fieldElemType, mapValue, fullName)
	if err != nil {
		return err
	}

	if !targetValue.Type().AssignableTo(value.Type()) {
		return errTypeMismatch
	}

	value.Set(targetValue)
	return nil
}

func (u *Unmarshaler) fillMapFromString(value reflect.Value, mapValue any) error {
	if !value.CanSet() {
		return errValueNotSettable
	}

	var str string
	switch v := mapValue.(type) {
	case fmt.Stringer:
		str = v.String()
	case string:
		str = v
	default:
		return errUnsupportedType
	}

	t := value.Type()
	if t.Kind() == reflect.Map && t.Key() == reflect.TypeFor[string]() && Deref(t.Elem()) == durationType &&
		!value.Addr().Type().Implements(reflect.TypeFor[json.Unmarshaler]()) {
		return fillDurationMapFromString(value, str)
	}

	return jsonx.UnmarshalFromString(str, value.Addr().Interface())
}

func fillDurationMapFromString(value reflect.Value, str string) error {
	var entries map[string]any
	if err := jsonx.UnmarshalFromString(str, &entries); err != nil {
		return err
	}

	// Match encoding/json: null clears the map, while objects reuse existing entries.
	if entries == nil {
		value.SetZero()
		return nil
	}
	if value.IsNil() {
		value.Set(reflect.MakeMapWithSize(value.Type(), len(entries)))
	}

	elemType := value.Type().Elem()
	for key, entry := range entries {
		elem := reflect.New(elemType).Elem()
		switch v := entry.(type) {
		case nil:
			// Keep the zero value.
		case string:
			if err := fillDurationElement(elemType, elem, v); err != nil {
				return err
			}
		case json.Number:
			if err := setValueFromString(durationType.Kind(), elem, v.String()); err != nil {
				return err
			}
		default:
			return errTypeMismatch
		}

		value.SetMapIndex(reflect.ValueOf(key), elem)
	}

	return nil
}

func (u *Unmarshaler) fillSlice(fieldType reflect.Type, value reflect.Value,
	mapValue any, fullName string) error {
	if !value.CanSet() {
		return errValueNotSettable
	}

	refValue := reflect.ValueOf(mapValue)
	if refValue.Kind() != reflect.Slice {
		return newTypeMismatchErrorWithHint(fullName, reflect.Slice.String(), refValue.Type().String())
	}
	if refValue.IsNil() {
		return nil
	}

	baseType := Deref(fieldType).Elem()
	dereffedBaseType := Deref(baseType)
	dereffedBaseKind := dereffedBaseType.Kind()
	if refValue.Len() == 0 {
		SetValue(fieldType, value, reflect.MakeSlice(Deref(fieldType), 0, 0))
		return nil
	}

	var valid bool
	conv := reflect.MakeSlice(Deref(fieldType), refValue.Len(), refValue.Cap())
	customKind := u.resolveCustomUnmarshaler(baseType)

	for i := 0; i < refValue.Len(); i++ {
		ithValue := refValue.Index(i).Interface()
		if ithValue == nil {
			if customKind == customUnmarshalerJson && baseType.Kind() != reflect.Ptr {
				valid = true
				if err := u.unmarshalJsonValue(conv.Index(i), nil); err != nil {
					return err
				}
			}
			continue
		}

		valid = true
		sliceFullName := fmt.Sprintf("%s[%d]", fullName, i)

		if customKind != customUnmarshalerNone {
			if ok, err := u.unmarshalWithCustomKind(customKind, conv.Index(i), ithValue); ok {
				if err != nil {
					return err
				}
				continue
			}
		}

		switch dereffedBaseKind {
		case reflect.Struct:
			if err := u.fillStructElement(baseType, conv.Index(i), ithValue, sliceFullName); err != nil {
				return err
			}
		case reflect.Slice:
			if err := u.fillSlice(baseType, conv.Index(i), ithValue, sliceFullName); err != nil {
				return err
			}
		default:
			if err := u.fillSliceValue(conv, i, dereffedBaseKind, ithValue, sliceFullName); err != nil {
				return err
			}
		}
	}

	if valid {
		SetValue(fieldType, value, conv)
	}

	return nil
}

func (u *Unmarshaler) fillSliceFromString(fieldType reflect.Type, value reflect.Value,
	mapValue any, fullName string) error {
	var slice []any
	switch v := mapValue.(type) {
	case fmt.Stringer:
		if err := jsonx.UnmarshalFromString(v.String(), &slice); err != nil {
			return fmt.Errorf("fullName: `%s`, error: `%w`", fullName, err)
		}
	case string:
		if err := jsonx.UnmarshalFromString(v, &slice); err != nil {
			return fmt.Errorf("fullName: `%s`, error: `%w`", fullName, err)
		}
	default:
		return errUnsupportedType
	}

	baseFieldType := Deref(fieldType).Elem()
	baseFieldKind := Deref(baseFieldType).Kind()
	conv := reflect.MakeSlice(Deref(fieldType), len(slice), cap(slice))
	customKind := u.resolveCustomUnmarshaler(baseFieldType)

	for i := 0; i < len(slice); i++ {
		if slice[i] == nil {
			if customKind == customUnmarshalerJson && baseFieldType.Kind() != reflect.Ptr {
				if err := u.unmarshalJsonValue(conv.Index(i), nil); err != nil {
					return err
				}
				continue
			}
		} else if customKind != customUnmarshalerNone {
			if ok, err := u.unmarshalWithCustomKind(customKind, conv.Index(i), slice[i]); ok {
				if err != nil {
					return err
				}
				continue
			}
		}

		if err := u.fillSliceValue(conv, i, baseFieldKind, slice[i], fullName); err != nil {
			return err
		}
	}

	SetValue(fieldType, value, conv)
	return nil
}

func (u *Unmarshaler) fillSliceValue(slice reflect.Value, index int,
	baseKind reflect.Kind, value any, fullName string) error {
	if value == nil {
		return errNilSliceElement
	}

	ithVal := slice.Index(index)
	ithValType := ithVal.Type()

	switch v := value.(type) {
	case fmt.Stringer:
		return setValueFromString(baseKind, ithVal, v.String())
	case string:
		if Deref(ithValType) == durationType {
			return fillDurationElement(ithValType, ithVal, v)
		}

		return setValueFromString(baseKind, ithVal, v)
	case map[string]any:
		// deref to handle both pointer and non-pointer types.
		switch Deref(ithValType).Kind() {
		case reflect.Struct:
			return u.fillStructElement(ithValType, ithVal, v, fullName)
		case reflect.Map:
			return u.fillMap(ithValType, ithVal, value, fullName)
		default:
			return errTypeMismatch
		}
	default:
		// don't need to consider the difference between int, int8, int16, int32, int64,
		// uint, uint8, uint16, uint32, uint64, because they're handled as json.Number.
		if ithVal.Kind() == reflect.Ptr {
			baseType := Deref(ithValType)
			if !reflect.TypeOf(value).AssignableTo(baseType) {
				return errTypeMismatch
			}

			target := reflect.New(baseType).Elem()
			target.Set(reflect.ValueOf(value))
			SetValue(ithValType, ithVal, target)
			return nil
		}

		if !reflect.TypeOf(value).AssignableTo(ithValType) {
			return errTypeMismatch
		}

		ithVal.Set(reflect.ValueOf(value))
		return nil
	}
}

func (u *Unmarshaler) fillSliceWithDefault(derefedType reflect.Type, value reflect.Value,
	defaultValue, fullName string) error {
	baseFieldType := Deref(derefedType.Elem())
	key := sliceDefaultKey{elemType: baseFieldType, value: defaultValue}
	defaultCacheLock.Lock()
	slice, ok := defaultCache[key]
	defaultCacheLock.Unlock()
	if !ok {
		if baseFieldType.Kind() == reflect.String {
			slice = parseGroupedSegments(defaultValue)
		} else if err := jsonx.UnmarshalFromString(defaultValue, &slice); err != nil {
			if baseFieldType != durationType {
				return err
			}

			// Also accept unquoted durations such as [1s,200ms].
			slice = parseGroupedSegments(defaultValue)
		}

		defaultCacheLock.Lock()
		defaultCache[key] = slice
		defaultCacheLock.Unlock()
	}

	return u.fillSlice(derefedType, value, slice, fullName)
}

func (u *Unmarshaler) fillStructElement(baseType reflect.Type, target reflect.Value,
	value any, fullName string) error {
	val, ok := value.(map[string]any)
	if !ok {
		return errTypeMismatch
	}

	// use Deref(baseType) to get the base type in case the type is a pointer type.
	ptr := reflect.New(Deref(baseType))
	if err := u.unmarshal(val, ptr.Interface(), fullName); err != nil {
		return err
	}

	SetValue(baseType, target, ptr.Elem())
	return nil
}

func (u *Unmarshaler) fillUnmarshalerStruct(fieldType reflect.Type,
	value reflect.Value, targetValue string) error {
	if !value.CanSet() {
		return errValueNotSettable
	}

	baseType := Deref(fieldType)
	target := reflect.New(baseType)
	switch u.key {
	case jsonTagKey:
		unmarshaler, ok := reflect.TypeAssert[json.Unmarshaler](target)
		if !ok {
			return errUnsupportedType
		}

		if err := unmarshaler.UnmarshalJSON([]byte(targetValue)); err != nil {
			return err
		}
	default:
		return errUnsupportedType
	}

	value.Set(target)
	return nil
}

func (u *Unmarshaler) generateMap(keyType, elemType reflect.Type, mapValue any,
	fullName string) (reflect.Value, error) {
	mapType := reflect.MapOf(keyType, elemType)
	valueType := reflect.TypeOf(mapValue)
	if mapType == valueType {
		return reflect.ValueOf(mapValue), nil
	}

	var decodeTextKey bool
	if keyType != valueType.Key() {
		if valueType.Key().Kind() != reflect.String || !implementsTextUnmarshaler(keyType) {
			return emptyValue, errTypeMismatch
		}
		decodeTextKey = true
	}

	refValue := reflect.ValueOf(mapValue)
	targetValue := reflect.MakeMapWithSize(mapType, refValue.Len())
	dereffedElemType := Deref(elemType)
	dereffedElemKind := dereffedElemType.Kind()

	customKind := u.resolveCustomUnmarshaler(elemType)

	for _, key := range refValue.MapKeys() {
		targetKey := key
		if decodeTextKey {
			targetKey = reflect.New(keyType).Elem()
			if _, err := unmarshalTextValue(targetKey, key.String()); err != nil {
				return emptyValue, err
			}
		}

		keythValue := refValue.MapIndex(key)
		keythData := keythValue.Interface()
		mapFullName := fmt.Sprintf("%s[%s]", fullName, key.String())

		if keythData == nil {
			if customKind == customUnmarshalerJson && elemType.Kind() != reflect.Ptr {
				elem := reflect.New(elemType).Elem()
				if err := u.unmarshalJsonValue(elem, nil); err != nil {
					return emptyValue, err
				}

				targetValue.SetMapIndex(targetKey, elem)
				continue
			}
		} else if customKind != customUnmarshalerNone {
			elem := reflect.New(elemType).Elem()
			if ok, err := u.unmarshalWithCustomKind(customKind, elem, keythData); ok {
				if err != nil {
					return emptyValue, err
				}

				targetValue.SetMapIndex(targetKey, elem)
				continue
			}
		}

		switch dereffedElemKind {
		case reflect.Slice:
			target := reflect.New(elemType)
			if err := u.fillSlice(elemType, target.Elem(), keythData, mapFullName); err != nil {
				return emptyValue, err
			}

			targetValue.SetMapIndex(targetKey, target.Elem())
		case reflect.Struct:
			keythMap, ok := keythData.(map[string]any)
			if !ok {
				return emptyValue, errTypeMismatch
			}

			target := reflect.New(dereffedElemType)
			if err := u.unmarshal(keythMap, target.Interface(), mapFullName); err != nil {
				return emptyValue, err
			}

			SetMapIndexValue(elemType, targetValue, targetKey, target.Elem())
		case reflect.Map:
			keythMap, ok := keythData.(map[string]any)
			if !ok {
				return emptyValue, errTypeMismatch
			}

			innerValue, err := u.generateMap(elemType.Key(), elemType.Elem(), keythMap, mapFullName)
			if err != nil {
				return emptyValue, err
			}

			targetValue.SetMapIndex(targetKey, innerValue)
		default:
			val := keythValue
			switch v := keythData.(type) {
			case bool, string:
				val = reflect.ValueOf(v)
				if s, ok := v.(string); ok && dereffedElemType == durationType {
					val = reflect.New(durationType).Elem()
					if err := fillDurationElement(durationType, val, s); err != nil {
						return emptyValue, err
					}
				}
			case json.Number:
				val = reflect.New(dereffedElemType).Elem()
				if err := setValueFromString(dereffedElemKind, val, v.String()); err != nil {
					return emptyValue, err
				}
			}

			if val.Kind() != dereffedElemKind || !val.Type().AssignableTo(dereffedElemType) {
				return emptyValue, errTypeMismatch
			}

			SetMapIndexValue(elemType, targetValue, targetKey, val)
		}
	}

	return targetValue, nil
}

// implementsDirectJsonUnmarshaler reports whether t itself (without dereferencing)
// implements json.Unmarshaler under the "json" tag. Used by the legacy struct string
// unmarshaler path to preserve historical pointer-field behavior.
func (u *Unmarshaler) implementsDirectJsonUnmarshaler(t reflect.Type) bool {
	switch u.key {
	case jsonTagKey:
		return t.Implements(jsonUnmarshalerType)
	default:
		return false
	}
}

// implementsNonStructJsonUnmarshaler reports whether the dereferenced non-struct type of t
// implements json.Unmarshaler on its pointer receiver under the "json" tag. Struct types
// are excluded so embedded json.Unmarshaler fields (such as time.Time or *time.Time) keep
// going through normal struct unmarshaling instead of invoking promoted UnmarshalJSON.
func (u *Unmarshaler) implementsNonStructJsonUnmarshaler(t reflect.Type) bool {
	derefed := Deref(t)
	if derefed.Kind() == reflect.Struct {
		return false
	}

	return u.implementsDirectJsonUnmarshaler(reflect.PointerTo(derefed))
}

func implementsTextUnmarshaler(t reflect.Type) bool {
	return reflect.PointerTo(Deref(t)).Implements(textUnmarshalerType)
}

func (u *Unmarshaler) resolveCustomUnmarshaler(t reflect.Type) customUnmarshalerKind {
	if u.implementsNonStructJsonUnmarshaler(t) {
		return customUnmarshalerJson
	}
	if implementsTextUnmarshaler(t) {
		return customUnmarshalerText
	}
	return customUnmarshalerNone
}

func (u *Unmarshaler) parseOptionsWithContext(field reflect.StructField, m Valuer, fullName string) (
	string, *fieldOptionsWithContext, error) {
	key, options, err := parseKeyAndOptions(u.key, field)
	if err != nil {
		return "", nil, err
	} else if options == nil {
		return key, nil, nil
	}

	if u.opts.canonicalKey != nil {
		key = u.opts.canonicalKey(key)

		if len(options.OptionalDep) > 0 {
			// need to create a new fieldOption, because the original one is shared through cache.
			options = &fieldOptions{
				fieldOptionsWithContext: fieldOptionsWithContext{
					Inherit:    options.Inherit,
					FromString: options.FromString,
					Optional:   options.Optional,
					Options:    options.Options,
					Default:    options.Default,
					EnvVar:     options.EnvVar,
					Range:      options.Range,
				},
				OptionalDep: u.opts.canonicalKey(options.OptionalDep),
			}
		}
	}

	if u.opts.fillDefault {
		return key, &options.fieldOptionsWithContext, nil
	}

	optsWithContext, err := options.toOptionsWithContext(key, m, fullName)
	if err != nil {
		return "", nil, err
	}

	return key, optsWithContext, nil
}

func (u *Unmarshaler) processAnonymousField(field reflect.StructField, value reflect.Value,
	m valuerWithParent, fullName string) error {
	key, options, err := u.parseOptionsWithContext(field, m, fullName)
	if err != nil {
		return err
	}

	if key == ignoreKey {
		return nil
	}

	if options.optional() {
		return u.processAnonymousFieldOptional(field, value, key, m, fullName)
	}

	return u.processAnonymousFieldRequired(field, value, m, fullName)
}

func (u *Unmarshaler) processAnonymousFieldOptional(field reflect.StructField, value reflect.Value,
	key string, m valuerWithParent, fullName string) error {
	derefedFieldType := Deref(field.Type)

	switch derefedFieldType.Kind() {
	case reflect.Struct:
		return u.processAnonymousStructFieldOptional(field.Type, value, key, m, fullName)
	default:
		return u.processNamedField(field, value, m, fullName)
	}
}

func (u *Unmarshaler) processAnonymousFieldRequired(field reflect.StructField, value reflect.Value,
	m valuerWithParent, fullName string) error {
	fieldType := field.Type
	maybeNewValue(fieldType, value)
	derefedFieldType := Deref(fieldType)
	indirectValue := reflect.Indirect(value)

	switch derefedFieldType.Kind() {
	case reflect.Struct:
		for i := 0; i < derefedFieldType.NumField(); i++ {
			if err := u.processField(derefedFieldType.Field(i), indirectValue.Field(i),
				m, fullName); err != nil {
				return err
			}
		}
	default:
		if err := u.processNamedField(field, indirectValue, m, fullName); err != nil {
			return err
		}
	}

	return nil
}

func (u *Unmarshaler) processAnonymousStructFieldOptional(fieldType reflect.Type,
	value reflect.Value, key string, m valuerWithParent, fullName string) error {
	var filled bool
	var required int
	var requiredFilled int
	var indirectValue reflect.Value
	derefedFieldType := Deref(fieldType)

	for i := 0; i < derefedFieldType.NumField(); i++ {
		subField := derefedFieldType.Field(i)
		fieldKey, fieldOpts, err := u.parseOptionsWithContext(subField, m, fullName)
		if err != nil {
			return err
		}

		_, hasValue := getValue(m, fieldKey, u.opts.opaqueKeys)
		if hasValue {
			if !filled {
				filled = true
				maybeNewValue(fieldType, value)
				indirectValue = reflect.Indirect(value)
			}
			if err = u.processField(subField, indirectValue.Field(i), m, fullName); err != nil {
				return err
			}
		}
		if !fieldOpts.optional() {
			required++
			if hasValue {
				requiredFilled++
			}
		}
	}

	if filled && required != requiredFilled {
		return fmt.Errorf("%q is not fully set", key)
	}

	return nil
}

func (u *Unmarshaler) processField(field reflect.StructField, value reflect.Value,
	m valuerWithParent, fullName string) error {
	if usingDifferentKeys(u.key, field) {
		return nil
	}

	if field.Anonymous {
		return u.processAnonymousField(field, value, m, fullName)
	}

	return u.processNamedField(field, value, m, fullName)
}

func (u *Unmarshaler) processFieldNotFromString(fieldType reflect.Type, value reflect.Value,
	vp valueWithParent, opts *fieldOptionsWithContext, fullName string) error {
	derefedFieldType := Deref(fieldType)
	typeKind := derefedFieldType.Kind()
	mapValue := vp.value
	valueKind := reflect.TypeOf(mapValue).Kind()

	switch {
	case valueKind == reflect.Map && typeKind == reflect.Struct:
		mv, ok := mapValue.(map[string]any)
		if !ok {
			return errTypeMismatch
		}

		return u.processFieldStruct(fieldType, value, &simpleValuer{
			current: mapValuer(mv),
			parent:  vp.parent,
		}, fullName)
	case typeKind == reflect.Slice && valueKind == reflect.Slice:
		return u.fillSlice(fieldType, value, mapValue, fullName)
	case valueKind == reflect.Map && typeKind == reflect.Map:
		return u.fillMap(fieldType, value, mapValue, fullName)
	case valueKind == reflect.String && typeKind == reflect.Map:
		return u.fillMapFromString(value, mapValue)
	case valueKind == reflect.String && typeKind == reflect.Slice:
		// try to find out if it's a byte slice,
		// more details https://pkg.go.dev/encoding/json#Marshal
		// array and slice values encode as JSON arrays,
		// except that []byte encodes as a base64-encoded string,
		// and a nil slice encoded as the null JSON value.
		// https://stackoverflow.com/questions/34089750/marshal-byte-to-json-giving-a-strange-string
		if fieldType.Elem().Kind() == reflect.Uint8 {
			// check whether string type, because the kind of some other types can be string
			if strVal, ok := mapValue.(string); ok {
				if decodedBytes, err := base64.StdEncoding.DecodeString(strVal); err == nil {
					value.Set(reflect.ValueOf(decodedBytes))
					return nil
				}
			}
		}

		return u.fillSliceFromString(fieldType, value, mapValue, fullName)
	case valueKind == reflect.String && derefedFieldType == durationType:
		v, err := convertToString(mapValue, fullName)
		if err != nil {
			return err
		}

		return fillDurationValue(fieldType, value, v)
	case valueKind == reflect.String && typeKind == reflect.Struct && u.implementsDirectJsonUnmarshaler(fieldType):
		v, err := convertToString(mapValue, fullName)
		if err != nil {
			return err
		}

		return u.fillUnmarshalerStruct(fieldType, value, v)
	default:
		return u.processFieldPrimitive(fieldType, value, mapValue, opts, fullName)
	}
}

func (u *Unmarshaler) processFieldPrimitive(fieldType reflect.Type, value reflect.Value,
	mapValue any, opts *fieldOptionsWithContext, fullName string) error {
	typeKind := Deref(fieldType).Kind()
	valueKind := reflect.TypeOf(mapValue).Kind()

	switch v := mapValue.(type) {
	case json.Number:
		return u.processFieldPrimitiveWithJSONNumber(fieldType, value, v, opts, fullName)
	default:
		if typeKind == valueKind {
			if err := validateValueInOptions(mapValue, opts.options()); err != nil {
				return err
			}

			return fillWithSameType(fieldType, value, mapValue, opts)
		}
	}

	return newTypeMismatchError(fullName)
}

func (u *Unmarshaler) processFieldPrimitiveWithJSONNumber(fieldType reflect.Type, value reflect.Value,
	v json.Number, opts *fieldOptionsWithContext, fullName string) error {
	baseType := Deref(fieldType)
	typeKind := baseType.Kind()

	if err := validateJsonNumberRange(v, opts); err != nil {
		return err
	}

	if err := validateValueInOptions(v, opts.options()); err != nil {
		return err
	}

	target := reflect.New(Deref(fieldType)).Elem()

	switch typeKind {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if err := setValueFromString(typeKind, target, v.String()); err != nil {
			return err
		}
	case reflect.Float32:
		fValue, err := v.Float64()
		if err != nil {
			return err
		}

		// target has the dereferenced float32 type, avoiding dereferencing nil nested pointers on value.
		if target.OverflowFloat(fValue) {
			return fmt.Errorf("parsing %q as float32: value out of range", v.String())
		}

		target.SetFloat(fValue)
	case reflect.Float64:
		fValue, err := v.Float64()
		if err != nil {
			return err
		}

		target.SetFloat(fValue)
	default:
		return newTypeMismatchErrorWithHint(fullName, typeKind.String(), numberTypeString)
	}

	SetValue(fieldType, value, target)

	return nil
}

func (u *Unmarshaler) processFieldStruct(fieldType reflect.Type, value reflect.Value,
	m valuerWithParent, fullName string) error {
	if fieldType.Kind() == reflect.Ptr {
		baseType := Deref(fieldType)
		target := reflect.New(baseType).Elem()
		if err := u.unmarshalWithFullName(m, target.Addr().Interface(), fullName); err != nil {
			return err
		}

		SetValue(fieldType, value, target)
	} else if err := u.unmarshalWithFullName(m, value.Addr().Interface(), fullName); err != nil {
		return err
	}

	return nil
}

func (u *Unmarshaler) unmarshalWithCustomKind(kind customUnmarshalerKind,
	value reflect.Value, mapValue any) (bool, error) {
	switch kind {
	case customUnmarshalerJson:
		return true, u.unmarshalJsonValue(value, mapValue)
	case customUnmarshalerText:
		return unmarshalTextValue(value, mapValue)
	default:
		return false, nil
	}
}

func (u *Unmarshaler) unmarshalJsonValue(value reflect.Value, mapValue any) error {
	data, err := jsonx.Marshal(mapValue)
	if err != nil {
		return err
	}

	targetType := value.Type()
	target := reflect.New(Deref(targetType))
	unmarshaler, _ := reflect.TypeAssert[json.Unmarshaler](target)
	if err := unmarshaler.UnmarshalJSON(data); err != nil {
		return err
	}

	SetValue(targetType, value, target.Elem())
	return nil
}

func unmarshalTextValue(value reflect.Value, mapValue any) (bool, error) {
	var data []byte
	switch mv := mapValue.(type) {
	case string:
		data = []byte(mv)
	case []byte:
		data = mv
	default:
		return false, nil
	}

	targetType := value.Type()
	target := reflect.New(Deref(targetType))
	unmarshaler, _ := reflect.TypeAssert[encoding.TextUnmarshaler](target)
	if err := unmarshaler.UnmarshalText(data); err != nil {
		return true, err
	}

	SetValue(targetType, value, target.Elem())
	return true, nil
}

func (u *Unmarshaler) processFieldWithEnvValue(fieldType reflect.Type, value reflect.Value,
	envVal string, opts *fieldOptionsWithContext, fullName string) error {
	if err := validateValueInOptions(envVal, opts.options()); err != nil {
		return err
	}

	if implementsTextUnmarshaler(value.Type()) {
		if _, err := unmarshalTextValue(value, envVal); err != nil {
			return fmt.Errorf("unmarshal field %q with environment variable, %w", fullName, err)
		}

		return nil
	}

	derefType := Deref(fieldType)
	derefKind := derefType.Kind()
	switch {
	case derefKind == reflect.String:
		SetValue(fieldType, value, toReflectValue(derefType, envVal))
		return nil
	case derefKind == reflect.Bool:
		val, err := strconv.ParseBool(envVal)
		if err != nil {
			return fmt.Errorf("unmarshal field %q with environment variable, %w", fullName, err)
		}

		SetValue(fieldType, value, toReflectValue(derefType, val))
		return nil
	case derefType == durationType:
		// time.Duration is a special case, its derefKind is reflect.Int64.
		if err := fillDurationValue(fieldType, value, envVal); err != nil {
			return fmt.Errorf("unmarshal field %q with environment variable, %w", fullName, err)
		}

		return nil
	default:
		return u.processFieldPrimitiveWithJSONNumber(fieldType, value, json.Number(envVal), opts, fullName)
	}
}

func (u *Unmarshaler) processNamedField(field reflect.StructField, value reflect.Value,
	m valuerWithParent, fullName string) error {
	if !field.IsExported() {
		return nil
	}

	key, opts, err := u.parseOptionsWithContext(field, m, fullName)
	if err != nil {
		return err
	}

	if key == ignoreKey {
		return nil
	}

	fullName = join(fullName, key)
	if opts != nil && len(opts.EnvVar) > 0 {
		envVal := proc.Env(opts.EnvVar)
		if len(envVal) > 0 {
			return u.processFieldWithEnvValue(field.Type, value, envVal, opts, fullName)
		}
	}

	canonicalKey := key
	if u.opts.canonicalKey != nil {
		canonicalKey = u.opts.canonicalKey(key)
	}

	valuer := createValuer(m, opts)
	mapValue, hasValue := getValue(valuer, canonicalKey, u.opts.opaqueKeys)

	// When fillDefault is used, m is a null value, hasValue must be false, all priority judgments fillDefault.
	if u.opts.fillDefault {
		if !value.IsZero() {
			return fmt.Errorf("set the default value, %q must be zero", fullName)
		}
		return u.processNamedFieldWithoutValue(field.Type, value, opts, fullName)
	} else if !hasValue {
		return u.processNamedFieldWithoutValue(field.Type, value, opts, fullName)
	}

	if u.opts.fromArray {
		fieldKind := field.Type.Kind()
		if fieldKind != reflect.Slice && fieldKind != reflect.Array {
			valueKind := reflect.TypeOf(mapValue).Kind()
			if valueKind == reflect.Slice || valueKind == reflect.Array {
				val := reflect.ValueOf(mapValue)
				if val.Len() > 0 {
					mapValue = val.Index(0).Interface()
				}
			}
		}
	}

	return u.processNamedFieldWithValue(field.Type, value, valueWithParent{
		value:  mapValue,
		parent: valuer,
	}, key, opts, fullName)
}

func (u *Unmarshaler) processNamedFieldWithValue(fieldType reflect.Type, value reflect.Value,
	vp valueWithParent, key string, opts *fieldOptionsWithContext, fullName string) error {
	mapValue := vp.value
	if mapValue == nil {
		if value.CanSet() && value.Kind() != reflect.Ptr && u.implementsNonStructJsonUnmarshaler(value.Type()) {
			return u.unmarshalJsonValue(value, nil)
		}
		if opts.optional() {
			return nil
		}

		return fmt.Errorf("field %q mustn't be nil", key)
	}

	if !value.CanSet() {
		return fmt.Errorf("field %q is not settable", key)
	}

	customKind := u.resolveCustomUnmarshaler(value.Type())
	if ok, err := u.unmarshalWithCustomKind(customKind, value, mapValue); ok {
		return err
	}

	maybeNewValue(fieldType, value)

	fieldKind := Deref(fieldType).Kind()
	switch fieldKind {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.Struct:
		return u.processFieldNotFromString(fieldType, value, vp, opts, fullName)
	default:
		if u.opts.fromString || opts.fromString() {
			return u.processNamedFieldWithValueFromString(fieldType, value, mapValue,
				key, opts, fullName)
		}

		return u.processFieldNotFromString(fieldType, value, vp, opts, fullName)
	}
}

func (u *Unmarshaler) processNamedFieldWithValueFromString(fieldType reflect.Type, value reflect.Value,
	mapValue any, key string, opts *fieldOptionsWithContext, fullName string) error {
	valueKind := reflect.TypeOf(mapValue).Kind()
	if valueKind != reflect.String {
		return fmt.Errorf("the value in map is not string, but %s", valueKind)
	}

	options := opts.options()
	if len(options) > 0 {
		var checkValue string
		switch mt := mapValue.(type) {
		case string:
			checkValue = mt
		case fmt.Stringer:
			checkValue = mt.String()
		default:
			return fmt.Errorf("the value in map is not string or json.Number, but %s",
				valueKind.String())
		}

		if !slices.Contains(options, checkValue) {
			return fmt.Errorf(`value "%s" for field %q is not defined in options "%v"`,
				mapValue, key, options)
		}
	}

	if str, ok := mapValue.(string); ok && Deref(fieldType) == durationType {
		// Fall back to integer parsing for bare nanosecond counts.
		if d, err := time.ParseDuration(str); err == nil {
			if err := validateValueRange(int64(d), opts); err != nil {
				return err
			}

			SetValue(fieldType, value, reflect.ValueOf(d))
			return nil
		}
	}

	return fillPrimitive(fieldType, value, mapValue, opts, fullName)
}

func (u *Unmarshaler) processNamedFieldWithoutValue(fieldType reflect.Type, value reflect.Value,
	opts *fieldOptionsWithContext, fullName string) error {
	derefedType := Deref(fieldType)
	fieldKind := derefedType.Kind()
	if defaultValue, ok := opts.getDefault(); ok {
		if derefedType == durationType {
			return fillDurationValue(fieldType, value, defaultValue)
		}

		if implementsTextUnmarshaler(value.Type()) {
			_, err := unmarshalTextValue(value, defaultValue)
			return err
		}

		switch fieldKind {
		case reflect.Array, reflect.Slice:
			return u.fillSliceWithDefault(derefedType, value, defaultValue, fullName)
		default:
			return setValueFromString(fieldKind, value, defaultValue)
		}
	}

	if u.opts.fillDefault {
		if fieldType.Kind() != reflect.Ptr && fieldKind == reflect.Struct {
			return u.processFieldNotFromString(fieldType, value, valueWithParent{
				value: emptyMap,
			}, opts, fullName)
		}
		return nil
	}

	switch fieldKind {
	case reflect.Array, reflect.Map, reflect.Slice:
		if !opts.optional() {
			return u.processFieldNotFromString(fieldType, value, valueWithParent{
				value: emptyMap,
			}, opts, fullName)
		}
	case reflect.Struct:
		if !opts.optional() {
			required, err := structValueRequired(u.key, derefedType)
			if err != nil {
				return err
			}

			if required {
				return fmt.Errorf("%q is not set", fullName)
			}

			return u.processFieldNotFromString(fieldType, value, valueWithParent{
				value: emptyMap,
			}, opts, fullName)
		}
	default:
		if !opts.optional() {
			return newInitError(fullName)
		}
	}

	return nil
}

func (u *Unmarshaler) unmarshal(i, v any, fullName string) error {
	valueType := reflect.TypeOf(v)
	if valueType.Kind() != reflect.Ptr {
		return errValueNotSettable
	}

	rv := reflect.ValueOf(v)
	elemType := Deref(valueType)
	if !rv.IsNil() && !isNilMap(i) {
		targetVal := rv.Elem()
		customKind := u.resolveCustomUnmarshaler(targetVal.Type())
		if i == nil {
			if customKind == customUnmarshalerJson {
				if targetVal.Kind() == reflect.Ptr {
					targetVal.SetZero()
					return nil
				}
				return u.unmarshalJsonValue(targetVal, nil)
			}
		} else if ok, err := u.unmarshalWithCustomKind(customKind, targetVal, i); ok {
			return err
		}
	}

	switch iv := i.(type) {
	case map[string]any:
		if elemType.Kind() != reflect.Struct {
			return errTypeMismatch
		}

		return u.unmarshalValuer(mapValuer(iv), v, fullName)
	case []any:
		if elemType.Kind() != reflect.Slice {
			return errTypeMismatch
		}

		return u.fillSlice(elemType, rv.Elem(), iv, fullName)
	default:
		return errUnsupportedType
	}
}

func isNilMap(i any) bool {
	m, ok := i.(map[string]any)
	return ok && m == nil
}

func (u *Unmarshaler) unmarshalValuer(m Valuer, v any, fullName string) error {
	return u.unmarshalWithFullName(simpleValuer{current: m}, v, fullName)
}

func (u *Unmarshaler) unmarshalWithFullName(m valuerWithParent, v any, fullName string) error {
	rv := reflect.ValueOf(v)
	if err := ValidatePtr(rv); err != nil {
		return err
	}

	valueType := reflect.TypeOf(v)
	baseType := Deref(valueType)
	if baseType.Kind() != reflect.Struct {
		return errValueNotStruct
	}

	valElem := rv.Elem()
	if valElem.Kind() == reflect.Ptr {
		target := reflect.New(baseType).Elem()
		SetValue(valueType.Elem(), valElem, target)
		valElem = target
	}

	numFields := baseType.NumField()
	for i := 0; i < numFields; i++ {
		typeField := baseType.Field(i)
		valueField := valElem.Field(i)
		if err := u.processField(typeField, valueField, m, fullName); err != nil {
			return err
		}
	}

	return nil
}

// WithStringValues customizes an Unmarshaler with number values from strings.
func WithStringValues() UnmarshalOption {
	return func(opt *unmarshalOptions) {
		opt.fromString = true
	}
}

// WithCanonicalKeyFunc customizes an Unmarshaler with Canonical Key func.
func WithCanonicalKeyFunc(f func(string) string) UnmarshalOption {
	return func(opt *unmarshalOptions) {
		opt.canonicalKey = f
	}
}

// WithDefault customizes an Unmarshaler with fill default values.
func WithDefault() UnmarshalOption {
	return func(opt *unmarshalOptions) {
		opt.fillDefault = true
	}
}

// WithFromArray customizes an Unmarshaler with converting array values to non-array types.
// For example, if the field type is []string, and the value is [hello],
// the field type can be `string`, instead of `[]string`.
// Typically, this option is used for unmarshaling from form values.
func WithFromArray() UnmarshalOption {
	return func(opt *unmarshalOptions) {
		opt.fromArray = true
	}
}

// WithOpaqueKeys customizes an Unmarshaler with opaque keys.
// Opaque keys are keys that are not processed by the unmarshaler.
func WithOpaqueKeys() UnmarshalOption {
	return func(opt *unmarshalOptions) {
		opt.opaqueKeys = true
	}
}

func createValuer(v valuerWithParent, opts *fieldOptionsWithContext) valuerWithParent {
	if opts.inherit() {
		return recursiveValuer{
			current: v,
			parent:  v.Parent(),
		}
	}

	return simpleValuer{
		current: v,
		parent:  v.Parent(),
	}
}

// fillDurationElement fills value, an element of a slice or a map, from dur.
// A string without a unit is taken as nanoseconds, like a number.
func fillDurationElement(elemType reflect.Type, value reflect.Value, dur string) error {
	err := fillDurationValue(elemType, value, dur)
	if err != nil && setValueFromString(durationType.Kind(), value, dur) == nil {
		return nil
	}

	return err
}

func fillDurationValue(fieldType reflect.Type, value reflect.Value, dur string) error {
	d, err := time.ParseDuration(dur)
	if err != nil {
		return err
	}

	SetValue(fieldType, value, reflect.ValueOf(d))

	return nil
}

func fillPrimitive(fieldType reflect.Type, value reflect.Value, mapValue any,
	opts *fieldOptionsWithContext, fullName string) error {
	if !value.CanSet() {
		return errValueNotSettable
	}

	baseType := Deref(fieldType)
	if fieldType.Kind() == reflect.Ptr {
		target := reflect.New(baseType).Elem()
		switch mapValue.(type) {
		case string, json.Number:
			SetValue(fieldType, value, target)
			value = target
		}
	}

	switch v := mapValue.(type) {
	case string:
		return validateAndSetValue(baseType.Kind(), value, v, opts)
	case json.Number:
		if err := validateJsonNumberRange(v, opts); err != nil {
			return err
		}
		return setValueFromString(baseType.Kind(), value, v.String())
	default:
		return newTypeMismatchError(fullName)
	}
}

func fillWithSameType(fieldType reflect.Type, value reflect.Value, mapValue any,
	opts *fieldOptionsWithContext) error {
	if !value.CanSet() {
		return errValueNotSettable
	}

	if err := validateValueRange(mapValue, opts); err != nil {
		return err
	}

	if fieldType.Kind() == reflect.Ptr {
		baseType := Deref(fieldType)
		target := reflect.New(baseType).Elem()
		setSameKindValue(baseType, target, mapValue)
		SetValue(fieldType, value, target)
	} else {
		setSameKindValue(fieldType, value, mapValue)
	}

	return nil
}

// getValue gets the value for the specific key, the key can be in the format of parentKey.childKey
func getValue(m valuerWithParent, key string, opaque bool) (any, bool) {
	keys := readKeys(key, opaque)
	return getValueWithChainedKeys(m, keys)
}

func getValueWithChainedKeys(m valuerWithParent, keys []string) (any, bool) {
	switch len(keys) {
	case 0:
		return nil, false
	case 1:
		v, ok := m.Value(keys[0])
		return v, ok
	default:
		if v, ok := m.Value(keys[0]); ok {
			if nextm, ok := v.(map[string]any); ok {
				return getValueWithChainedKeys(recursiveValuer{
					current: mapValuer(nextm),
					parent:  m,
				}, keys[1:])
			}
		}

		return nil, false
	}
}

func join(elem ...string) string {
	var builder strings.Builder

	var fillSep bool
	for _, e := range elem {
		if len(e) == 0 {
			continue
		}

		if fillSep {
			builder.WriteByte(delimiter)
		} else {
			fillSep = true
		}

		builder.WriteString(e)
	}

	return builder.String()
}

func newInitError(name string) error {
	return fmt.Errorf("field %q is not set", name)
}

func newTypeMismatchError(name string) error {
	return fmt.Errorf("type mismatch for field %q", name)
}

func newTypeMismatchErrorWithHint(name, expectType, actualType string) error {
	return fmt.Errorf("type mismatch for field %q, expect %q, actual %q",
		name, expectType, actualType)
}

func readKeys(key string, opaque bool) []string {
	if opaque {
		return []string{key}
	}

	cacheKeysLock.Lock()
	keys, ok := cacheKeys[key]
	cacheKeysLock.Unlock()
	if ok {
		return keys
	}

	keys = strings.FieldsFunc(key, func(c rune) bool {
		return c == delimiter
	})
	cacheKeysLock.Lock()
	cacheKeys[key] = keys
	cacheKeysLock.Unlock()

	return keys
}

func setSameKindValue(targetType reflect.Type, target reflect.Value, value any) {
	if reflect.ValueOf(value).Type().AssignableTo(targetType) {
		target.Set(reflect.ValueOf(value))
	} else {
		target.Set(reflect.ValueOf(value).Convert(targetType))
	}
}
