package dartgen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDartCommandWithEmbeddedStruct(t *testing.T) {
	const apiContent = "" +
		"syntax = \"v1\"\n" +
		"type (\n" +
		"\tCommon {\n" +
		"\t\tID int `json:\"id\"`\n" +
		"\t}\n" +
		"\tHealthReq {}\n" +
		"\tHealthRsp {\n" +
		"\t\tCommon\n" +
		"\t}\n" +
		")\n" +
		"@server (\n" +
		"\tprefix: /test\n" +
		"\tgroup: test\n" +
		")\n" +
		"service main {\n" +
		"\t@handler GetSomeTestHandler\n" +
		"\tget /some-test (HealthReq) returns (HealthRsp)\n" +
		"}\n"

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
	generated := string(data)
	for _, want := range []string{"class HealthRsp", "final num id;", "'id'"} {
		if !strings.Contains(generated, want) {
			t.Errorf("generated Dart does not contain %q:\n%s", want, generated)
		}
	}
	if strings.Contains(generated, "final  ;") || strings.Contains(generated, "this.,") {
		t.Errorf("generated Dart still contains an unnamed embedded field:\n%s", generated)
	}
}
