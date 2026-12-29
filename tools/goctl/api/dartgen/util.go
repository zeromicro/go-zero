package dartgen

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/api/util"
)

const (
	formTagKey   = "form"
	pathTagKey   = "path"
	headerTagKey = "header"
)

func normalizeHandlerName(handlerName string) string {
	handler := strings.Replace(handlerName, "Handler", "", 1)
	handler = lowCamelCase(handler)
	return handler
}

func lowCamelCase(s string) string {
	if len(s) < 1 {
		return ""
	}

	s = util.ToCamelCase(util.ToSnakeCase(s))
	return util.ToLower(s[:1]) + s[1:]
}

func getBaseName(str string) string {
	return path.Base(str)
}

// flattenInlineTypes returns a copy of api with anonymous (embedded) struct
// members expanded into their fields. The Dart generator has no equivalent of
// Go's embedding, and the Go/JSON shape of an embedded struct is flat, so
// every inline member has to be replaced by the members it contributes.
// Routes are pointed at the same flattened definitions, because genApi reads
// route.RequestType directly while convertDataType rewrites api.Types in place.
func flattenInlineTypes(api *spec.ApiSpec) (*spec.ApiSpec, error) {
	if api == nil {
		return nil, nil
	}

	copied := *api
	copied.Types = make([]spec.Type, 0, len(api.Types))
	for _, ty := range api.Types {
		defined, ok := ty.(spec.DefineStruct)
		if !ok {
			copied.Types = append(copied.Types, ty)
			continue
		}

		members, err := flattenInlineMembers(defined.Members, map[string]bool{defined.RawName: true})
		if err != nil {
			return nil, err
		}
		defined.Members = members
		copied.Types = append(copied.Types, defined)
	}

	groups := make([]spec.Group, len(api.Service.Groups))
	for i, group := range api.Service.Groups {
		routes := make([]spec.Route, len(group.Routes))
		copy(routes, group.Routes)
		for j := range routes {
			routes[j].RequestType = flattenedType(copied.Types, routes[j].RequestType)
			routes[j].ResponseType = flattenedType(copied.Types, routes[j].ResponseType)
		}
		group.Routes = routes
		groups[i] = group
	}
	copied.Service.Groups = groups

	return &copied, nil
}

func flattenedType(types []spec.Type, tp spec.Type) spec.Type {
	if tp == nil {
		return nil
	}
	for _, ty := range types {
		if _, ok := ty.(spec.DefineStruct); ok && ty.Name() == tp.Name() {
			return ty
		}
	}
	return tp
}

// flattenInlineMembers clones members and replaces inline ones with the
// members of the referenced struct. A field declared on the outer struct wins
// over an embedded field with the same name, as it does in encoding/json.
func flattenInlineMembers(members []spec.Member, resolving map[string]bool) ([]spec.Member, error) {
	seen := make(map[string]bool, len(members))
	for _, member := range members {
		if member.IsInline {
			continue
		}
		for _, key := range memberKeys(member) {
			seen[key] = true
		}
	}

	var result []spec.Member
	for _, member := range members {
		member = cloneMember(member)
		if !member.IsInline {
			result = append(result, member)
			continue
		}

		embedded, err := embeddedStruct(member.Type)
		if err != nil {
			return nil, err
		}
		// The parser resolves inline types recursively; keep the same guard
		// here so a self-referential embedding cannot loop forever.
		if len(embedded.RawName) > 0 {
			if resolving[embedded.RawName] {
				continue
			}
			resolving[embedded.RawName] = true
		}
		children, err := flattenInlineMembers(embedded.Members, resolving)
		delete(resolving, embedded.RawName)
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			keys := memberKeys(child)
			var duplicate bool
			for _, key := range keys {
				if seen[key] {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
			for _, key := range keys {
				seen[key] = true
			}
			result = append(result, child)
		}
	}
	return result, nil
}

// memberKeys identifies a member by the Dart field it produces and by the
// serialized name of every tag that participates in generation.
func memberKeys(member spec.Member) []string {
	keys := []string{"field:" + lowCamelCase(member.Name)}
	for _, tag := range member.Tags() {
		switch tag.Key {
		case formTagKey, pathTagKey, headerTagKey, "json":
			keys = append(keys, tag.Key+":"+tag.Name)
		}
	}
	return keys
}

// embeddedStruct unwraps pointers around an embedded struct type. Unsupported
// inline types are reported instead of silently dropping their data.
func embeddedStruct(tp spec.Type) (spec.DefineStruct, error) {
	for {
		ptr, ok := tp.(spec.PointerType)
		if !ok {
			break
		}
		tp = ptr.Type
	}

	switch v := tp.(type) {
	case spec.DefineStruct:
		return v, nil
	case spec.NestedStruct:
		return spec.DefineStruct{RawName: v.RawName, Members: v.Members, Docs: v.Docs}, nil
	default:
		return spec.DefineStruct{}, fmt.Errorf("unsupported inline type %s", tp.Name())
	}
}

// cloneMember gives every flattened definition its own member slices, so
// convertDataType never converts the same member twice.
func cloneMember(member spec.Member) spec.Member {
	member.Type = cloneType(member.Type)
	member.Docs = append(spec.Doc(nil), member.Docs...)
	return member
}

func cloneType(tp spec.Type) spec.Type {
	switch v := tp.(type) {
	case spec.DefineStruct:
		v.Members = cloneMembers(v.Members)
		return v
	case spec.NestedStruct:
		v.Members = cloneMembers(v.Members)
		return v
	case spec.PointerType:
		v.Type = cloneType(v.Type)
		return v
	case spec.ArrayType:
		v.Value = cloneType(v.Value)
		return v
	case spec.MapType:
		v.Value = cloneType(v.Value)
		return v
	default:
		return tp
	}
}

func cloneMembers(members []spec.Member) []spec.Member {
	if members == nil {
		return nil
	}
	result := make([]spec.Member, len(members))
	for i, member := range members {
		result[i] = cloneMember(member)
	}
	return result
}

func getPropertyFromMember(member spec.Member) string {
	name, err := member.GetPropertyName()
	if err != nil {
		panic(fmt.Sprintf("cannot get property name of %q", member.Name))
	}
	return name
}

func isDirectType(s string) bool {
	return isAtomicType(s) || isListType(s) && isAtomicType(getCoreType(s))
}

func isAtomicType(s string) bool {
	switch s {
	case "String", "int", "double", "bool":
		return true
	default:
		return false
	}
}

func isNumberType(s string) bool {
	switch s {
	case "int", "double":
		return true
	default:
		return false
	}
}

func isListType(s string) bool {
	return strings.HasPrefix(s, "List<")
}

func isClassListType(s string) bool {
	return isListType(s) && !isAtomicType(getCoreType(s))
}

func isAtomicListType(s string) bool {
	return isListType(s) && isAtomicType(getCoreType(s))
}

func isListItemsNullable(s string) bool {
	return isListType(s) && isNullableType(getCoreType(s))
}

func isMapType(s string) bool {
	return strings.HasPrefix(s, "Map<")
}

// Only interface types are nullable
func isNullableType(s string) bool {
	return strings.HasSuffix(s, "?")
}

func appendNullCoalescing(member spec.Member) string {
	if isNullableType(member.Type.Name()) {
		return "m['" + getPropertyFromMember(member) + "'] == null ? null : "
	}
	return ""
}

// To be compatible with omitempty tags in Golang
// Only set default value for non-nullable types
func appendDefaultEmptyValue(s string) string {
	if isNullableType(s) {
		return ""
	}

	if isAtomicType(s) {
		switch s {
		case "String":
			return `?? ""`
		case "int":
			return "?? 0"
		case "double":
			return "?? 0.0"
		case "bool":
			return "?? false"
		default:
			panic(errors.New("unknown atomic type"))
		}
	}
	if isListType(s) {
		return "?? []"
	}
	if isMapType(s) {
		return "?? {}"
	}
	return ""
}

func getCoreType(s string) string {
	if isAtomicType(s) {
		return s
	}
	if isListType(s) {
		s = strings.Replace(s, "List<", "", -1)
		return strings.Replace(s, ">", "", -1)
	}
	return s
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return !os.IsNotExist(err)
}

func buildSpecType(tp spec.Type, name string) spec.Type {
	switch v := tp.(type) {
	case spec.PrimitiveType:
		return spec.PrimitiveType{RawName: name}
	case spec.MapType:
		return spec.MapType{RawName: name, Key: v.Key, Value: v.Value}
	case spec.ArrayType:
		return spec.ArrayType{RawName: name, Value: v.Value}
	case spec.InterfaceType:
		return spec.InterfaceType{RawName: name}
	case spec.PointerType:
		return spec.PointerType{RawName: name, Type: v.Type}
	}
	return tp
}

func specTypeToDart(tp spec.Type) (string, error) {
	switch v := tp.(type) {
	case spec.DefineStruct:
		return tp.Name(), nil
	case spec.PrimitiveType:
		r, ok := primitiveType(tp.Name())
		if !ok {
			return "", fmt.Errorf("unsupported primitive type %s", tp.Name())
		}
		return r, nil
	case spec.MapType:
		valueType, err := specTypeToDart(v.Value)
		if err != nil {
			return "", err
		}

		return fmt.Sprintf("Map<String, %s>", valueType), nil
	case spec.ArrayType:
		if tp.Name() == "[]byte" {
			return "List<int>", nil
		}

		valueType, err := specTypeToDart(v.Value)
		if err != nil {
			return "", err
		}

		s := getBaseType(valueType)
		if len(s) != 0 {
			return s, nil
		}
		return fmt.Sprintf("List<%s>", valueType), nil
	case spec.InterfaceType:
		return "Object?", nil
	case spec.PointerType:
		valueType, err := specTypeToDart(v.Type)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s?", valueType), nil
	}

	return "", fmt.Errorf("unsupported primitive type %s", tp.Name())
}

func getBaseType(valueType string) string {
	switch valueType {
	case "int":
		return "List<int>"
	case "double":
		return "List<double>"
	case "boolean":
		return "List<bool>"
	case "String":
		return "List<String>"
	default:
		return ""
	}
}

func primitiveType(tp string) (string, bool) {
	switch tp {
	case "string":
		return "String", true
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "rune":
		return "int", true
	case "float32", "float64":
		return "double", true
	case "bool":
		return "bool", true
	}

	return "", false
}

func hasUrlPathParams(route spec.Route) bool {
	ds, ok := route.RequestType.(spec.DefineStruct)
	if !ok {
		return false
	}

	return len(route.RequestTypeName()) > 0 && len(ds.GetTagMembers(pathTagKey)) > 0
}

func extractPositionalParamsFromPath(route spec.Route) string {
	ds, ok := route.RequestType.(spec.DefineStruct)
	if !ok {
		return ""
	}

	tagMembers := ds.GetTagMembers(pathTagKey)
	params := make([]string, 0, len(tagMembers))
	for _, member := range tagMembers {
		dartType := member.Type.Name()
		params = append(params, fmt.Sprintf("%s %s", dartType, getPropertyFromMember(member)))
	}

	return strings.Join(params, ", ")
}

func makeDartRequestUrlPath(route spec.Route) string {
	path := route.Path
	if route.RequestType == nil {
		return `"` + path + `"`
	}

	ds, ok := route.RequestType.(spec.DefineStruct)
	if !ok {
		return path
	}

	for _, member := range ds.GetTagMembers(pathTagKey) {
		paramName := member.Tags()[0].Name
		path = strings.ReplaceAll(path, ":"+paramName, "${"+getPropertyFromMember(member)+"}")
	}

	return `"` + path + `"`
}
