package util

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zeromicro/go-zero/tools/goctl/test"
)

func TestIsTemplate(t *testing.T) {
	executor := test.NewExecutor[string, bool]()
	executor.Add([]test.Data[string, bool]{
		{
			Name: "empty",
			Want: false,
		},
		{
			Name:  "invalid",
			Input: "{foo}",
			Want:  false,
		},
		{
			Name:  "invalid",
			Input: "{.foo}",
			Want:  false,
		},
		{
			Name:  "invalid",
			Input: "$foo",
			Want:  false,
		},
		{
			Name:  "invalid",
			Input: "{{foo}}",
			Want:  false,
		},
		{
			Name:  "invalid",
			Input: "{{.}}",
			Want:  false,
		},
		{
			Name:  "valid",
			Input: "{{.foo}}",
			Want:  true,
		},
		{
			Name:  "valid",
			Input: "{{.foo.bar}}",
			Want:  true,
		},
	}...)
	executor.Run(t, IsTemplateVariable)
}

func TestTemplateVariable(t *testing.T) {
	executor := test.NewExecutor[string, string]()
	executor.Add([]test.Data[string, string]{
		{
			Name: "empty",
		},
		{
			Name:  "invalid",
			Input: "{foo}",
		},
		{
			Name:  "invalid",
			Input: "{.foo}",
		},
		{
			Name:  "invalid",
			Input: "$foo",
		},
		{
			Name:  "invalid",
			Input: "{{foo}}",
		},
		{
			Name:  "invalid",
			Input: "{{.}}",
		},
		{
			Name:  "valid",
			Input: "{{.foo}}",
			Want:  "foo",
		},
		{
			Name:  "valid",
			Input: "{{.foo.bar}}",
			Want:  "foo.bar",
		},
	}...)
	executor.Run(t, TemplateVariable)
}

func TestTemplateOnSave(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "out")
	var events [][2]bool
	tmpl := With("test").Parse("same").OnSave(func(path string, existed, written bool) {
		require.Equal(t, file, path)
		events = append(events, [2]bool{existed, written})
	})
	require.NoError(t, tmpl.SaveTo(nil, file, false))
	require.NoError(t, tmpl.SaveTo(nil, file, false))
	require.NoError(t, tmpl.SaveTo(nil, file, true))
	require.Error(t, tmpl.SaveTo(nil, dir, true))
	require.Error(t, tmpl.Parse("{{").SaveTo(nil, file, true))
	require.Equal(t, [][2]bool{{false, true}, {true, false}, {true, true}}, events)
}
