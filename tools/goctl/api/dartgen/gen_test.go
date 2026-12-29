package dartgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
)

func generateDart(t *testing.T, apiContent string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	apiFile := filepath.Join(dir, "test.api")
	if err := os.WriteFile(apiFile, []byte(apiContent), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "dart")

	oldAPI, oldDir, oldHost, oldScheme, oldLegacy := VarStringAPI, VarStringDir, VarStringHostname, VarStringScheme, VarStringLegacy
	t.Cleanup(func() {
		VarStringAPI, VarStringDir, VarStringHostname, VarStringScheme, VarStringLegacy = oldAPI, oldDir, oldHost, oldScheme, oldLegacy
	})
	VarStringAPI, VarStringDir = apiFile, outDir
	VarStringHostname, VarStringScheme = "example.com", "https"
	VarStringLegacy = false

	if err := DartCommand(nil, nil); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(outDir, "data", "main.dart"))
	if err != nil {
		t.Fatal(err)
	}
	api, err := os.ReadFile(filepath.Join(outDir, "api", "main.dart"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data), string(api)
}

// dartClassBody restricts assertions to the body of one generated class.
func dartClassBody(t *testing.T, generated, name string) string {
	t.Helper()
	start := strings.Index(generated, "class "+name+" {")
	if start < 0 {
		t.Fatalf("class %s not found in:\n%s", name, generated)
	}
	open := start + strings.Index(generated[start:], "{")
	depth := 0
	for i := open; i < len(generated); i++ {
		switch generated[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return generated[open+1 : i]
			}
		}
	}
	t.Fatalf("class %s is not terminated in:\n%s", name, generated)
	return ""
}

func testAPI(types, route string) string {
	return "syntax = \"v1\"\n" + types +
		"@server (\n\tprefix: /test\n\tgroup: test\n)\n" +
		"service main {\n" + route + "}\n"
}

const (
	embeddedTypes = "type (\n" +
		"\tCommon {\n" +
		"\t\tID int `json:\"id\"`\n" +
		"\t}\n" +
		"\tHealthReq {}\n" +
		"\tHealthRsp {\n" +
		"\t\tCommon\n" +
		"\t}\n" +
		")\n"
	embeddedRoute = "\t@handler GetSomeTestHandler\n" +
		"\tget /some-test (HealthReq) returns (HealthRsp)\n"
	pathRoute = "\t@handler GetTestHandler\n" +
		"\tget /test/:id (Req) returns (Rsp)\n"
	postRoute = "\t@handler GetTestHandler\n" +
		"\tpost /test (Req)\n"
)

func TestDartCommandWithEmbeddedStruct(t *testing.T) {
	data, _ := generateDart(t, testAPI(embeddedTypes, embeddedRoute))
	body := dartClassBody(t, data, "HealthRsp")
	for _, want := range []string{"final num id;", "'id'"} {
		if !strings.Contains(body, want) {
			t.Errorf("HealthRsp does not contain %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "final  ;") || strings.Contains(body, "this.,") {
		t.Errorf("HealthRsp still contains an unnamed embedded field:\n%s", body)
	}
}

func TestDartCommandWithPathParams(t *testing.T) {
	tests := []struct {
		name  string
		types string
	}{
		{
			name: "path field",
			types: "type (\n" +
				"\tReq {\n\t\tID string `path:\"id\"`\n\t}\n" +
				"\tRsp {\n\t\tMsg string `json:\"msg\"`\n\t}\n" +
				")\n",
		},
		{
			name: "embedded path field",
			types: "type (\n" +
				"\tCommon {\n\t\tID string `path:\"id\"`\n\t}\n" +
				"\tReq {\n\t\tCommon\n\t}\n" +
				"\tRsp {\n\t\tMsg string `json:\"msg\"`\n\t}\n" +
				")\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, api := generateDart(t, testAPI(tt.types, pathRoute))
			if !strings.Contains(api, "String id") {
				t.Errorf("generated api misses the Dart type String id:\n%s", api)
			}
			if strings.Contains(api, "string id") {
				t.Errorf("generated api uses the Go type string id:\n%s", api)
			}
			if !strings.Contains(api, "${id}") {
				t.Errorf("generated api does not interpolate the path param:\n%s", api)
			}
		})
	}
}

func TestDartCommandWithEmbeddedPointer(t *testing.T) {
	types := "type (\n" +
		"\tCommon {\n\t\tID int `json:\"id\"`\n\t}\n" +
		"\tReq {\n\t\t*Common\n\t}\n" +
		")\n"
	data, _ := generateDart(t, testAPI(types, postRoute))
	body := dartClassBody(t, data, "Req")
	if !strings.Contains(body, "final num id;") || !strings.Contains(body, "'id'") {
		t.Errorf("embedded pointer lost the id field:\n%s", body)
	}
	if strings.Contains(body, "return {};") {
		t.Errorf("Req.toJson() returns an empty map:\n%s", body)
	}
}

func TestDartCommandWithShadowedField(t *testing.T) {
	types := "type (\n" +
		"\tCommon {\n\t\tID int `json:\"id\"`\n\t}\n" +
		"\tReq {\n" +
		"\t\tCommon\n" +
		"\t\tID string `json:\"id\"`\n" +
		"\t}\n" +
		")\n"
	data, _ := generateDart(t, testAPI(types, postRoute))
	body := dartClassBody(t, data, "Req")
	if !strings.Contains(body, "final String id;") {
		t.Errorf("outer field did not win:\n%s", body)
	}
	if strings.Contains(body, "final num id;") {
		t.Errorf("shadowed embedded field still emitted:\n%s", body)
	}
	if got := strings.Count(body, "required this.id"); got != 1 {
		t.Errorf("required this.id appears %d times, want 1:\n%s", got, body)
	}
	if got := strings.Count(body, "'id'"); got != 2 {
		t.Errorf("'id' appears %d times, want 2:\n%s", got, body)
	}
}

func TestDartCommandWithNestedEmbeddedStruct(t *testing.T) {
	types := "type (\n" +
		"\tCommon {\n" +
		"\t\tItem {\n\t\t\tValue string `json:\"value\"`\n\t\t} `json:\"item\"`\n" +
		"\t}\n" +
		"\tReq {\n\t\tCommon\n\t}\n" +
		")\n"
	data, _ := generateDart(t, testAPI(types, postRoute))
	if got := strings.Count(data, "class Item {"); got != 1 {
		t.Errorf("inner class Item emitted %d times, want 1:\n%s", got, data)
	}
	if !strings.Contains(dartClassBody(t, data, "Item"), "final String value;") {
		t.Errorf("inner class Item lost its value field:\n%s", data)
	}
	if !strings.Contains(dartClassBody(t, data, "Req"), "final Item item;") {
		t.Errorf("Req lost the nested item field:\n%s", data)
	}
}

func TestFlattenInlineTypesSyncsRouteTypes(t *testing.T) {
	common := spec.DefineStruct{
		RawName: "Common",
		Members: []spec.Member{{Name: "ID", Type: spec.PrimitiveType{RawName: "string"}, Tag: "`path:\"id\"`"}},
	}
	req := spec.DefineStruct{
		RawName: "Req",
		Members: []spec.Member{{IsInline: true, Type: common}},
	}
	api := &spec.ApiSpec{
		Types:   []spec.Type{common, req},
		Service: spec.Service{Groups: []spec.Group{{Routes: []spec.Route{{RequestType: req}}}}},
	}
	flat, err := flattenInlineTypes(api)
	if err != nil {
		t.Fatal(err)
	}
	defined, ok := flat.Service.Groups[0].Routes[0].RequestType.(spec.DefineStruct)
	if !ok {
		t.Fatal("route request type is not a DefineStruct")
	}
	if len(defined.Members) != 1 || defined.Members[0].IsInline || defined.Members[0].Name != "ID" {
		t.Fatalf("route request type is not flattened: %+v", defined.Members)
	}
	if &defined.Members[0] != &flat.Types[1].(spec.DefineStruct).Members[0] {
		t.Fatal("route request type does not share the flattened definition")
	}
}

func TestFlattenInlineTypesReportsUnsupportedInline(t *testing.T) {
	api := &spec.ApiSpec{Types: []spec.Type{spec.DefineStruct{
		RawName: "Req",
		Members: []spec.Member{{IsInline: true, Type: spec.PrimitiveType{RawName: "string"}}},
	}}}
	_, err := flattenInlineTypes(api)
	if err == nil || !strings.Contains(err.Error(), "unsupported inline type string") {
		t.Fatalf("flattenInlineTypes() error = %v, want unsupported inline type string", err)
	}
}
