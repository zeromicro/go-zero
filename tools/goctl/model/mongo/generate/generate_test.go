package generate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/config"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

var testTypes = `
	type User struct{}
	type Class struct{}
`

func TestDo(t *testing.T) {
	t.Run("should generate model", func(t *testing.T) {
		cfg, err := config.NewConfig(config.DefaultFormat)
		assert.Nil(t, err)

		tempDir := pathx.MustTempDir()
		typesfile := filepath.Join(tempDir, "types.go")
		err = os.WriteFile(typesfile, []byte(testTypes), 0o666)
		assert.Nil(t, err)

		err = Do(&Context{
			Types:  []string{"User", "Class"},
			Cache:  false,
			Output: tempDir,
			Cfg:    cfg,
		})

		assert.Nil(t, err)
	})

	t.Run("missing config", func(t *testing.T) {
		tempDir := t.TempDir()
		typesfile := filepath.Join(tempDir, "types.go")
		err := os.WriteFile(typesfile, []byte(testTypes), 0o666)
		assert.Nil(t, err)

		err = Do(&Context{
			Types:  []string{"User", "Class"},
			Cache:  false,
			Output: tempDir,
			Cfg:    nil,
		})
		assert.Error(t, err)
	})

	t.Run("invalid config", func(t *testing.T) {
		cfg := &config.Config{NamingFormat: "foo"}
		tempDir := t.TempDir()
		typesfile := filepath.Join(tempDir, "types.go")
		err := os.WriteFile(typesfile, []byte(testTypes), 0o666)
		assert.Nil(t, err)

		err = Do(&Context{
			Types:  []string{"User", "Class"},
			Cache:  false,
			Output: tempDir,
			Cfg:    cfg,
		})
		assert.Error(t, err)
	})
}

func TestDoFilenameCollision(t *testing.T) {
	dir := t.TempDir()
	ctx := &Context{
		Types:  []string{"Account", "UserRole", "Userrole"},
		Output: dir,
		Cfg:    &config.Config{NamingFormat: config.DefaultFormat},
	}
	existing := filepath.Join(dir, "userrolemodelgen.go")
	require.NoError(t, os.WriteFile(existing, []byte("original"), 0644))
	require.EqualError(t, Do(ctx), `types "UserRole" and "Userrole" generate the same file "userroletypes.go"`)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	data, err := os.ReadFile(existing)
	require.NoError(t, err)
	require.Equal(t, "original", string(data))

	ctx.Cfg.NamingFormat = "go_zero"
	require.NoError(t, Do(ctx))
	for _, name := range []string{"user_role", "userrole"} {
		for _, suffix := range []string{"_types.go", "_model.go", "_model_gen.go"} {
			require.FileExists(t, filepath.Join(dir, name+suffix))
		}
	}
}

func TestDoOutputDirectoryConflict(t *testing.T) {
	for _, name := range []string{"user_types.go", "user_model_gen.go", "user_model.go", "error.go"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.Mkdir(filepath.Join(dir, name), 0755))
			sibling := filepath.Join(dir, "order_model_gen.go")
			require.NoError(t, os.WriteFile(sibling, []byte("original"), 0644))

			err := Do(&Context{
				Types:  []string{"Order", "User"},
				Output: dir,
				Cfg:    &config.Config{NamingFormat: "go_zero"},
			})
			require.ErrorContains(t, err, name)
			require.ErrorContains(t, err, "directory")
			data, err := os.ReadFile(sibling)
			require.NoError(t, err)
			require.Equal(t, "original", string(data))
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			require.Len(t, entries, 2)
		})
	}
}
