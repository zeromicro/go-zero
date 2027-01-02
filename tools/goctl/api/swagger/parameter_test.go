package swagger

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	apiSpec "github.com/zeromicro/go-zero/tools/goctl/api/spec"
)

func TestIsRequestBodyJson(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		hasJson  bool
		expected bool
	}{
		{"POST with JSON", http.MethodPost, true, true},
		{"POST without JSON", http.MethodPost, false, false},
		{"GET with JSON", http.MethodGet, true, false},
		{"PUT with JSON", http.MethodPut, true, true},
		{"PUT without JSON", http.MethodPut, false, false},
		{"PATCH with JSON", http.MethodPatch, true, true},
		{"PATCH without JSON", http.MethodPatch, false, false},
		{"DELETE with JSON", http.MethodDelete, true, true},
		{"DELETE without JSON", http.MethodDelete, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testStruct := createTestStruct("TestStruct", tt.hasJson)
			_, result := isRequestBodyJson(testingContext(t), tt.method, testStruct)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParametersFromType(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		useDefinitions bool
		hasJson        bool
		expectedCount  int
		expectedBody   bool
	}{
		{"POST JSON with definitions", http.MethodPost, true, true, 1, true},
		{"POST JSON without definitions", http.MethodPost, false, true, 1, true},
		{"PUT JSON with definitions", http.MethodPut, true, true, 1, true},
		{"PUT JSON without definitions", http.MethodPut, false, true, 1, true},
		{"PATCH JSON with definitions", http.MethodPatch, true, true, 1, true},
		{"PATCH JSON without definitions", http.MethodPatch, false, true, 1, true},
		{"DELETE JSON with definitions", http.MethodDelete, true, true, 1, true},
		{"DELETE JSON without definitions", http.MethodDelete, false, true, 1, true},
		{"GET with form", http.MethodGet, false, false, 1, false},
		{"POST with form", http.MethodPost, false, false, 1, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := Context{UseDefinitions: tt.useDefinitions}
			testStruct := createTestStruct("TestStruct", tt.hasJson)
			params := parametersFromType(ctx, tt.method, testStruct)

			assert.Equal(t, tt.expectedCount, len(params))
			if tt.expectedBody {
				assert.Equal(t, paramsInBody, params[0].In)
			} else if len(params) > 0 {
				assert.NotEqual(t, paramsInBody, params[0].In)
			}
		})
	}
}

func TestParametersFromType_EdgeCases(t *testing.T) {
	ctx := testingContext(t)

	params := parametersFromType(ctx, http.MethodPost, nil)
	assert.Empty(t, params)

	primitiveType := apiSpec.PrimitiveType{RawName: "string"}
	params = parametersFromType(ctx, http.MethodPost, primitiveType)
	assert.Empty(t, params)
}

// TestParametersFromType_ExampleField reproduces issue #5496:
// example= in path/form tags was not emitted in the generated swagger JSON.
func TestParametersFromType_ExampleField(t *testing.T) {
	ctx := testingContext(t)

	testStruct := apiSpec.DefineStruct{
		RawName: "Request",
		Members: []apiSpec.Member{
			{
				Name: "Name",
				Type: apiSpec.PrimitiveType{RawName: "string"},
				Tag:  `path:"name,options=you|me,example=nihao"`,
			},
			{
				Name: "Age",
				Type: apiSpec.PrimitiveType{RawName: "int"},
				Tag:  `form:"age,optional,range=[1:200],example=18"`,
			},
		},
	}

	params := parametersFromType(ctx, http.MethodGet, testStruct)
	assert.Len(t, params, 2)

	// path param should have example
	pathParam := params[0]
	assert.Equal(t, paramsInPath, pathParam.In)
	assert.Equal(t, "nihao", pathParam.SimpleSchema.Example, "path param example should be set")

	// form/query param should have example
	queryParam := params[1]
	assert.Equal(t, paramsInQuery, queryParam.In)
	assert.EqualValues(t, int64(18), queryParam.SimpleSchema.Example, "form param example should be set")
}

func TestParametersFromType_IgnoredHeader(t *testing.T) {
	req := apiSpec.DefineStruct{
		RawName: "Request",
		Members: []apiSpec.Member{
			{
				Name: "Internal",
				Type: apiSpec.PrimitiveType{RawName: "string"},
				Tag:  `header:"-"`,
			},
		},
	}

	assert.Empty(t, parametersFromType(testingContext(t), http.MethodGet, req))
}

func TestParametersFromType_Required(t *testing.T) {
	tests := []struct {
		name     string
		tag      string
		in       string
		required bool
	}{
		{"header", `header:"X-Token"`, paramsInHeader, true},
		{"optional header", `header:"X-Token,optional"`, paramsInHeader, false},
		{"optional header with space", `header:"X-Token, optional"`, paramsInHeader, false},
		{"optional header with dependency", `header:"X-Token,optional=X-User"`, paramsInHeader, false},
		{"header with default", `header:"X-Lang,default=en"`, paramsInHeader, false},
		{"header with options and default", `header:"X-Lang,options=en|zh,default=en"`, paramsInHeader, false},
		{"header with spaces around default", `header:"X-Lang, default = en"`, paramsInHeader, false},
		{"header with empty default", `header:"X-Lang,default="`, paramsInHeader, true},
		{"last default clears fallback", `header:"X-Lang,default=en,default="`, paramsInHeader, true},
		{"last default sets fallback", `header:"X-Lang,default=,default=en"`, paramsInHeader, false},
		{"optional with cleared default", `header:"X-Lang,default=en,optional,default="`, paramsInHeader, false},
		{"header with options", `header:"X-Lang,options=en|zh"`, paramsInHeader, true},
		{"optional enum value", `header:"X-Mode,options=[strict,optional,auto]"`, paramsInHeader, true},
		{"optional after enum", `header:"X-Mode,options=[strict,optional,auto],optional"`, paramsInHeader, false},
		{"default after enum", `header:"X-Mode,options=[strict,auto],default=auto"`, paramsInHeader, false},
		{"escaped comma", `header:"X-Mode,options=strict|auto\\,optional"`, paramsInHeader, true},
		{"path", `path:"id"`, paramsInPath, true},
		{"form", `form:"page"`, paramsInQuery, true},
		{"optional form", `form:"page,optional"`, paramsInQuery, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testStruct := apiSpec.DefineStruct{
				RawName: "Request",
				Members: []apiSpec.Member{
					{
						Name: "Field",
						Type: apiSpec.PrimitiveType{RawName: "string"},
						Tag:  tt.tag,
					},
				},
			}

			params := parametersFromType(testingContext(t), http.MethodGet, testStruct)
			assert.Len(t, params, 1)
			assert.Equal(t, tt.in, params[0].In)
			assert.Equal(t, tt.required, params[0].Required)
		})
	}
}

func createTestStruct(name string, hasJson bool) apiSpec.DefineStruct {
	tag := `form:"username"`
	if hasJson {
		tag = `json:"username"`
	}

	return apiSpec.DefineStruct{
		RawName: name,
		Members: []apiSpec.Member{
			{
				Name: "Username",
				Type: apiSpec.PrimitiveType{RawName: "string"},
				Tag:  tag,
			},
		},
	}
}

func TestParametersFromType_HeaderValues(t *testing.T) {
	tests := []struct {
		tag          string
		enum         []any
		def, example any
	}{
		{`header:"X-Lang,options=[ ]"`, []any{}, nil, nil},
		{`header:"X-Lang,options=[en, ]"`, []any{"en"}, nil, nil},
		{`header:"X-Lang,options=[en, ,fr]"`, []any{"en", "", "fr"}, nil, nil},
		{`header:"X-Lang,options=[en,optional,fr],default=en,default=fr"`, []any{"en", "optional", "fr"}, "fr", "fr"},
		{`header:"X-Lang,options=en|fr,default=en,default="`, []any{"en", "fr"}, nil, nil},
		{`header:"X-Lang,options=[en, fr],default=, default = en,example=fr"`, []any{"en", "fr"}, "en", "fr"},
		{`header:"X-Lang,options=[a\\,b,c|d],default=a\\,b"`, []any{"a,b", "c|d"}, "a,b", "a,b"},
		{`header:"X-Lang,options=en|fr,options=[de,es],default=es"`, []any{"de", "es"}, "es", "es"},
	}
	for _, tt := range tests {
		t.Run(tt.tag, func(t *testing.T) {
			req := apiSpec.DefineStruct{RawName: "Request", Members: []apiSpec.Member{
				{Name: "Lang", Type: apiSpec.PrimitiveType{RawName: "string"}, Tag: tt.tag},
			}}
			params := parametersFromType(testingContext(t), http.MethodGet, req)
			if assert.Len(t, params, 1) {
				assert.Equal(t, tt.enum, params[0].Enum)
				assert.Equal(t, tt.def, params[0].Default)
				assert.Equal(t, tt.example, params[0].Example)
				assert.Equal(t, tt.def == nil, params[0].Required)
			}
		})
	}
}
