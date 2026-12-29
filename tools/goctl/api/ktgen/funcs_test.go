package ktgen

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseType(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "string", want: "String"},
		{input: "bool", want: "Boolean"},
		{input: "int", want: "Int"},
		{input: "int8", want: "Int"},
		{input: "int16", want: "Int"},
		{input: "int32", want: "Int"},
		{input: "int64", want: "Long"},
		{input: "uint", want: "Long"},
		{input: "uint8", want: "Int"},
		{input: "uint16", want: "Int"},
		{input: "uint32", want: "Long"},
		{input: "uint64", want: "Long"},
		{input: "byte", want: "Int"},
		{input: "float32", want: "Double"},
		{input: "float64", want: "Double"},
		{input: "interface{}", want: "Any"},
		{input: "User", want: "User"},
		{input: "*User", want: "User"},
		{input: "[]byte", want: "String"},
		{input: "[]int64", want: "List<Long>"},
		{input: "[][]string", want: "List<List<String>>"},
		{input: "[]map[string]int", want: "List<Map<String,Int>>"},
		{input: "map[string]int", want: "Map<String,Int>"},
		{input: "map[string]*User", want: "Map<String,User>"},
		{input: "map[string][]string", want: "Map<String,List<String>>"},
		{input: "map[string]map[string]int64", want: "Map<String,Map<String,Long>>"},
		{input: "map[string]Roadmap", want: "Map<String,Roadmap>"},
		{input: "mapItem", want: "mapItem"},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			assert.Equal(t, test.want, parseType(test.input))
		})
	}
}
