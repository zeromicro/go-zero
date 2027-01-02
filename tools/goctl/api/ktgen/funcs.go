package ktgen

import (
	"log"
	"strings"
	"text/template"

	"github.com/iancoleman/strcase"
	"github.com/zeromicro/go-zero/tools/goctl/api/util"
)

var funcsMap = template.FuncMap{
	"lowCamelCase":    lowCamelCase,
	"routeToFuncName": routeToFuncName,
	"parseType":       parseType,
	"add":             add,
	"upperCase":       upperCase,
}

func lowCamelCase(s string) string {
	if len(s) < 1 {
		return ""
	}
	s = util.ToCamelCase(util.ToSnakeCase(s))
	return util.ToLower(s[:1]) + s[1:]
}

func routeToFuncName(method, path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	path = strings.ReplaceAll(path, "/", "_")
	path = strings.ReplaceAll(path, "-", "_")
	path = strings.ReplaceAll(path, ":", "With_")

	return strings.ToLower(method) + strcase.ToCamel(path)
}

func parseType(t string) string {
	t = strings.Replace(t, "*", "", -1)
	// encoding/json writes []byte as a base64 string
	if t == "[]byte" {
		return "String"
	}

	if strings.HasPrefix(t, "[]") {
		return "List<" + parseType(t[2:]) + ">"
	}

	if strings.HasPrefix(t, "map[") {
		_, value, ok := strings.Cut(t, "]")
		if !ok {
			log.Fatalf("bad type %q", t)
		}
		return "Map<String," + parseType(value) + ">"
	}

	switch t {
	case "string":
		return "String"
	case "int", "int8", "int16", "int32", "uint8", "uint16", "byte":
		return "Int"
	case "int64", "uint", "uint32", "uint64":
		return "Long"
	case "float", "float32", "float64":
		return "Double"
	case "bool":
		return "Boolean"
	case "interface{}":
		return "Any"
	default:
		return t
	}
}

func add(a, i int) int {
	return a + i
}

func upperCase(s string) string {
	return strings.ToUpper(s)
}
