package conf

import (
	"fmt"
	"log"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/zeromicro/go-zero/core/jsonx"
	"github.com/zeromicro/go-zero/core/mapping"
	"github.com/zeromicro/go-zero/internal/encoding"
)

const (
	jsonTagKey = "json"
	jsonTagSep = ','
)

var (
	fillDefaultUnmarshaler = mapping.NewUnmarshaler(jsonTagKey, mapping.WithDefault())
	loaders                = map[string]func([]byte, any) error{
		".json":  LoadFromJsonBytes,
		".json5": LoadFromJson5Bytes,
		".toml":  LoadFromTomlBytes,
		".yaml":  LoadFromYamlBytes,
		".yml":   LoadFromYamlBytes,
	}
)

// children and mapField should not be both filled.
// named fields and map cannot be bound to the same field name.
type fieldInfo struct {
	children map[string]*fieldInfo
	mapField *fieldInfo
}

// FillDefault fills the default values for the given v,
// and the premise is that the value of v must be guaranteed to be empty.
func FillDefault(v any) error {
	return fillDefaultUnmarshaler.Unmarshal(map[string]any{}, v)
}

// Load loads config into v from file, .json, .json5, .toml, .yaml and .yml are acceptable.
func Load(file string, v any, opts ...Option) error {
	content, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	extension := strings.ToLower(path.Ext(file))
	loader, ok := loaders[extension]
	if !ok {
		return fmt.Errorf("unrecognized file type: %s", file)
	}

	var opt options
	for _, o := range opts {
		o(&opt)
	}

	if opt.env {
		expanded, expandErr := expandConfigEnv(string(content), extension)
		if expandErr != nil {
			return expandErr
		}
		content = []byte(expanded)
	}
	return loader(content, v)
}

// LoadConfig loads config into v from file, .json, .json5, .toml, .yaml and .yml are acceptable.
// Deprecated: use Load instead.
func LoadConfig(file string, v any, opts ...Option) error {
	return Load(file, v, opts...)
}

// LoadFromJsonBytes loads config into v from content json bytes.
func LoadFromJsonBytes(content []byte, v any) error {
	info, err := buildFieldsInfo(reflect.TypeOf(v), "")
	if err != nil {
		return err
	}

	var m map[string]any
	if err = jsonx.Unmarshal(content, &m); err != nil {
		return err
	}

	addDottedFieldPaths(info)
	lowerCaseKeyMap, err := toLowerCaseKeyMap(m, info)
	if err != nil {
		return err
	}

	if err = mapping.UnmarshalJsonMap(lowerCaseKeyMap, v,
		mapping.WithCanonicalKeyFunc(toLowerCase)); err != nil {
		return err
	}

	return validate(v)
}

// LoadConfigFromJsonBytes loads config into v from content json bytes.
// Deprecated: use LoadFromJsonBytes instead.
func LoadConfigFromJsonBytes(content []byte, v any) error {
	return LoadFromJsonBytes(content, v)
}

// LoadFromTomlBytes loads config into v from content toml bytes.
func LoadFromTomlBytes(content []byte, v any) error {
	b, err := encoding.TomlToJson(content)
	if err != nil {
		return err
	}

	return LoadFromJsonBytes(b, v)
}

// LoadFromYamlBytes loads config into v from content yaml bytes.
func LoadFromYamlBytes(content []byte, v any) error {
	b, err := encoding.YamlToJson(content)
	if err != nil {
		return err
	}

	return LoadFromJsonBytes(b, v)
}

// LoadFromJson5Bytes loads config into v from content json5 bytes.
func LoadFromJson5Bytes(content []byte, v any) error {
	b, err := encoding.Json5ToJson(content)
	if err != nil {
		return err
	}

	return LoadFromJsonBytes(b, v)
}

// LoadConfigFromYamlBytes loads config into v from content yaml bytes.
// Deprecated: use LoadFromYamlBytes instead.
func LoadConfigFromYamlBytes(content []byte, v any) error {
	return LoadFromYamlBytes(content, v)
}

// MustLoad loads config into v from path, exits on error.
func MustLoad(path string, v any, opts ...Option) {
	if err := Load(path, v, opts...); err != nil {
		log.Fatalf("error: config file %s, %s", path, err.Error())
	}
}

func addOrMergeFields(info *fieldInfo, key string, child *fieldInfo, fullName string) error {
	if prev, ok := info.children[key]; ok {
		if child.mapField != nil {
			return newConflictKeyError(fullName)
		}

		if err := mergeFields(prev, child.children, fullName); err != nil {
			return err
		}
	} else {
		info.children[key] = child
	}

	return nil
}

func buildAnonymousFieldInfo(info *fieldInfo, lowerCaseName string, ft reflect.Type, fullName string) error {
	switch ft.Kind() {
	case reflect.Struct:
		fields, err := buildFieldsInfo(ft, fullName)
		if err != nil {
			return err
		}

		for k, v := range fields.children {
			if err = addOrMergeFields(info, k, v, fullName); err != nil {
				return err
			}
		}
	case reflect.Map:
		elemField, err := buildFieldsInfo(mapping.Deref(ft.Elem()), fullName)
		if err != nil {
			return err
		}

		if _, ok := info.children[lowerCaseName]; ok {
			return newConflictKeyError(fullName)
		}

		info.children[lowerCaseName] = &fieldInfo{mapField: elemField}
	default:
		if _, ok := info.children[lowerCaseName]; ok {
			return newConflictKeyError(fullName)
		}

		info.children[lowerCaseName] = &fieldInfo{
			children: make(map[string]*fieldInfo),
		}
	}

	return nil
}

func buildFieldsInfo(tp reflect.Type, fullName string) (*fieldInfo, error) {
	tp = mapping.Deref(tp)

	switch tp.Kind() {
	case reflect.Struct:
		return buildStructFieldsInfo(tp, fullName)
	case reflect.Array, reflect.Slice:
		return buildFieldsInfo(tp.Elem(), fullName)
	case reflect.Map:
		elemInfo, err := buildFieldsInfo(tp.Elem(), fullName)
		if err != nil {
			return nil, err
		}

		return &fieldInfo{mapField: elemInfo}, nil
	case reflect.Chan, reflect.Func:
		return nil, fmt.Errorf("unsupported type: %s, fullName: %s", tp.Kind(), fullName)
	default:
		return &fieldInfo{
			children: make(map[string]*fieldInfo),
		}, nil
	}
}

func buildNamedFieldInfo(info *fieldInfo, lowerCaseName string, ft reflect.Type, fullName string) error {
	finfo, err := buildFieldsInfo(ft, fullName)
	if err != nil {
		return err
	}

	return addOrMergeFields(info, lowerCaseName, finfo, fullName)
}

func buildStructFieldsInfo(tp reflect.Type, fullName string) (*fieldInfo, error) {
	info := &fieldInfo{
		children: make(map[string]*fieldInfo),
	}

	for i := 0; i < tp.NumField(); i++ {
		field := tp.Field(i)
		if !field.IsExported() {
			continue
		}

		name := getTagName(field)
		if name == "-" {
			continue
		}

		lowerCaseName := toLowerCase(name)
		ft := mapping.Deref(field.Type)
		// flatten anonymous fields
		if field.Anonymous {
			if err := buildAnonymousFieldInfo(info, lowerCaseName, ft,
				getFullName(fullName, lowerCaseName)); err != nil {
				return nil, err
			}
		} else if err := buildNamedFieldInfo(info, lowerCaseName, ft,
			getFullName(fullName, lowerCaseName)); err != nil {
			return nil, err
		}
	}

	return info, nil
}

// getTagName get the tag name of the given field, if no tag name, use file.Name.
// field.Name is returned on tags like `json:""` and `json:",optional"`.
func getTagName(field reflect.StructField) string {
	if tag, ok := field.Tag.Lookup(jsonTagKey); ok {
		if pos := strings.IndexByte(tag, jsonTagSep); pos >= 0 {
			tag = tag[:pos]
		}

		tag = strings.TrimSpace(tag)
		if len(tag) > 0 {
			return tag
		}
	}

	return field.Name
}

func mergeFields(prev *fieldInfo, children map[string]*fieldInfo, fullName string) error {
	if len(prev.children) == 0 || len(children) == 0 {
		return newConflictKeyError(fullName)
	}

	// merge fields
	for k, v := range children {
		if _, ok := prev.children[k]; ok {
			return newConflictKeyError(fullName)
		}

		prev.children[k] = v
	}

	return nil
}

// addDottedFieldPaths mirrors mapping's dotted lookup in the normalization
// tree. Do this after building the tree so synthetic paths cannot change the
// conflict checks for actual struct fields.
func addDottedFieldPaths(info *fieldInfo) {
	if info.mapField != nil {
		addDottedFieldPaths(info.mapField)
	}

	var dotted []string
	for name, child := range info.children {
		addDottedFieldPaths(child)
		if strings.ContainsRune(name, '.') {
			dotted = append(dotted, name)
		}
	}

	slices.Sort(dotted)
	for _, name := range dotted {
		keys := strings.FieldsFunc(name, func(r rune) bool { return r == '.' })
		child := info.children[name]
		delete(info.children, name)
		addFieldPath(info, keys, child)
	}
}

func addFieldPath(info *fieldInfo, keys []string, child *fieldInfo) {
	if len(keys) == 0 || info.mapField != nil {
		return
	}

	key := keys[0]
	next := info.children[key]
	if len(keys) == 1 {
		if next == nil {
			info.children[key] = child
		} else {
			mergeFieldPath(next, child)
		}
		return
	}

	if next == nil {
		next = &fieldInfo{children: make(map[string]*fieldInfo)}
		info.children[key] = next
	}
	addFieldPath(next, keys[1:], child)
}

func mergeFieldPath(dst, src *fieldInfo) {
	if dst.mapField != nil || src.mapField != nil {
		if dst.mapField != nil && src.mapField != nil {
			mergeFieldPath(dst.mapField, src.mapField)
		}
		return
	}

	for key, child := range src.children {
		if next := dst.children[key]; next != nil {
			mergeFieldPath(next, child)
		} else {
			dst.children[key] = child
		}
	}
}

func toLowerCase(s string) string {
	return strings.ToLower(s)
}

func toLowerCaseInterface(v any, info *fieldInfo) (any, error) {
	switch vv := v.(type) {
	case map[string]any:
		return toLowerCaseKeyMap(vv, info)
	case []any:
		arr := make([]any, len(vv))
		for i, elem := range vv {
			value, err := toLowerCaseInterface(elem, info)
			if err != nil {
				return nil, fmt.Errorf("element %d: %w", i, err)
			}
			arr[i] = value
		}
		return arr, nil
	default:
		return v, nil
	}
}

func toLowerCaseKeyMap(m map[string]any, info *fieldInfo) (map[string]any, error) {
	res := make(map[string]any, len(m))
	seen := make(map[string]string)

	for k, v := range m {
		key := k
		child := info.mapField
		if lower := toLowerCase(k); info.children[lower] != nil {
			if previous, ok := seen[lower]; ok {
				first, second := min(previous, k), max(previous, k)
				return nil, fmt.Errorf("ambiguous config keys %q and %q both map to field %q",
					first, second, lower)
			}
			seen[lower] = k
			key, child = lower, info.children[lower]
		}

		if child != nil {
			normalized, err := toLowerCaseInterface(v, child)
			if err != nil {
				return nil, fmt.Errorf("config key %q: %w", k, err)
			}
			v = normalized
		}
		res[key] = v
	}

	return res, nil
}

type conflictKeyError struct {
	key string
}

func newConflictKeyError(key string) conflictKeyError {
	return conflictKeyError{key: key}
}

func (e conflictKeyError) Error() string {
	return fmt.Sprintf("conflict key %s, pay attention to anonymous fields", e.key)
}

func getFullName(parent, child string) string {
	if len(parent) == 0 {
		return child
	}

	return parent + "." + child
}
