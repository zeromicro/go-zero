package swagger

import (
	"encoding/json"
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

func TestParametersFromType_PointerArrays(t *testing.T) {
	stringType := apiSpec.PrimitiveType{RawName: "string"}
	types := []struct {
		name string
		tp   apiSpec.Type
		want string
	}{
		{
			name: "pointer to array",
			tp:   apiSpec.PointerType{Type: apiSpec.ArrayType{Value: stringType}},
			want: `{"type":"string"}`,
		},
		{
			name: "array of pointers",
			tp:   apiSpec.ArrayType{Value: apiSpec.PointerType{Type: stringType}},
			want: `{"type":"string"}`,
		},
		{
			name: "array of array pointers",
			tp:   apiSpec.ArrayType{Value: apiSpec.PointerType{Type: apiSpec.ArrayType{Value: stringType}}},
			want: `{"type":"array","items":{"type":"string"}}`,
		},
	}
	params := []struct {
		in     string
		method string
		tag    string
	}{
		{in: paramsInHeader, method: http.MethodGet, tag: `header:"names"`},
		{in: paramsInPath, method: http.MethodGet, tag: `path:"names"`},
		{in: paramsInQuery, method: http.MethodGet, tag: `form:"names"`},
		{in: paramsInForm, method: http.MethodPost, tag: `form:"names"`},
	}

	for _, tt := range types {
		for _, param := range params {
			t.Run(tt.name+" in "+param.in, func(t *testing.T) {
				got := parametersFromType(testingContext(t), param.method, apiSpec.DefineStruct{
					RawName: "Request",
					Members: []apiSpec.Member{{Name: "Names", Type: tt.tp, Tag: param.tag}},
				})
				assert.Len(t, got, 1)
				assert.Equal(t, param.in, got[0].In)
				assert.Equal(t, swaggerTypeArray, got[0].Type)

				items, err := json.Marshal(got[0].Items)
				assert.NoError(t, err)
				assert.JSONEq(t, tt.want, string(items))
			})
		}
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
