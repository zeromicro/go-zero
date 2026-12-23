package command

import (
	_ "embed"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/config"
	"github.com/zeromicro/go-zero/tools/goctl/model/sql/gen"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

var (
	//go:embed testdata/user.sql
	sql string
	cfg = &config.Config{
		NamingFormat: "gozero",
	}
)

func TestFromDDl(t *testing.T) {
	err := gen.Clean()
	assert.Nil(t, err)

	err = fromDDL(ddlArg{
		src:      "./user.sql",
		dir:      pathx.MustTempDir(),
		cfg:      cfg,
		cache:    true,
		database: "go-zero",
		strict:   false,
	})
	assert.Equal(t, errNotMatched, err)

	// case dir is not exists
	unknownDir := filepath.Join(pathx.MustTempDir(), "test", "user.sql")
	err = fromDDL(ddlArg{
		src:      unknownDir,
		dir:      pathx.MustTempDir(),
		cfg:      cfg,
		cache:    true,
		database: "go_zero",
	})
	assert.True(t, func() bool {
		switch err.(type) {
		case *os.PathError:
			return true
		default:
			return false
		}
	}())

	// case empty src
	err = fromDDL(ddlArg{
		dir:      pathx.MustTempDir(),
		cfg:      cfg,
		cache:    true,
		database: "go_zero",
	})
	if err != nil {
		assert.Equal(t, "expected path or path globbing patterns, but nothing found", err.Error())
	}

	tempDir := filepath.Join(pathx.MustTempDir(), "test")
	err = pathx.MkdirIfNotExist(tempDir)
	if err != nil {
		return
	}

	user1Sql := filepath.Join(tempDir, "user1.sql")
	user2Sql := filepath.Join(tempDir, "user2.sql")

	err = os.WriteFile(user1Sql, []byte(sql), os.ModePerm)
	if err != nil {
		return
	}

	err = os.WriteFile(user2Sql, []byte(sql), os.ModePerm)
	if err != nil {
		return
	}

	_, err = os.Stat(user1Sql)
	assert.Nil(t, err)

	_, err = os.Stat(user2Sql)
	assert.Nil(t, err)

	filename := filepath.Join(tempDir, "usermodel.go")
	fromDDL := func(db string) {
		err = fromDDL(ddlArg{
			src:      filepath.Join(tempDir, "user*.sql"),
			dir:      tempDir,
			cfg:      cfg,
			cache:    true,
			database: db,
		})
		assert.Nil(t, err)

		_, err = os.Stat(filename)
		assert.Nil(t, err)
	}

	fromDDL("go_zero")
	_ = os.Remove(filename)
	fromDDL("go-zero")
	_ = os.Remove(filename)
	fromDDL("1gozero")
}

func Test_parseTableList(t *testing.T) {
	testData := []string{"foo", "b*", "bar", "back_up", "foo,bar,b*"}
	patterns := parseTableList(testData)
	actual := patterns.list()
	expected := []string{"foo", "b*", "bar", "back_up"}
	sort.Slice(actual, func(i, j int) bool {
		return actual[i] > actual[j]
	})
	sort.Slice(expected, func(i, j int) bool {
		return expected[i] > expected[j]
	})
	assert.Equal(t, strings.Join(expected, ","), strings.Join(actual, ","))

	matchTestData := map[string]bool{
		"foo":     true,
		"bar":     true,
		"back_up": true,
		"bit":     true,
		"ab":      false,
		"b":       true,
	}
	for v, expected := range matchTestData {
		actual := patterns.Match(v)
		assert.Equal(t, expected, actual)
	}
}

func TestDDLModelFilenameCollision(t *testing.T) {
	const first = "CREATE TABLE user_role (id bigint NOT NULL AUTO_INCREMENT, PRIMARY KEY (id));\n"
	const second = "CREATE TABLE userrole (id bigint NOT NULL AUTO_INCREMENT, PRIMARY KEY (id));\n"
	for _, tc := range []struct {
		name  string
		files []string
	}{
		{"one file", []string{first + second}},
		{"multiple files", []string{second, first}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, dir := t.TempDir(), t.TempDir()
			for i, ddl := range tc.files {
				require.NoError(t, os.WriteFile(filepath.Join(src, strconv.Itoa(i)+".sql"), []byte(ddl), 0644))
			}
			arg := ddlArg{src: filepath.Join(src, "*.sql"), dir: dir, cfg: cfg}
			require.EqualError(t, fromDDL(arg), `tables "user_role" and "userrole" generate the same file "userrolemodel_gen.go"`)
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			require.Empty(t, entries)

			arg.cfg = &config.Config{NamingFormat: "go_zero"}
			require.NoError(t, fromDDL(arg))
			for _, stem := range []string{"user_role_model", "userrole_model"} {
				require.FileExists(t, filepath.Join(dir, stem+".go"))
				require.FileExists(t, filepath.Join(dir, stem+"_gen.go"))
			}
		})
	}
}
