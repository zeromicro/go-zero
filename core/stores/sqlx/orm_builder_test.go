package sqlx

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/stores/builder"
	"github.com/zeromicro/go-zero/core/stores/dbtest"
)

func TestBuilderEmbeddedColumns(t *testing.T) {
	type Profile struct {
		ID             int `db:"id"`
		sql.NullString `db:"nickname"`
	}
	type Wrapper struct{ *Profile }
	type Audit struct {
		Updated int `db:"updated"`
	}
	type Row struct {
		Wrapper
		*Audit    `db:"-"`
		time.Time `db:"created"`
		Name      string
	}

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		cols := builder.RawFieldNames(Row{}, true)
		require.Equal(t, []string{"id", "nickname", "created", "Name"}, cols)
		now := time.Unix(123, 0).UTC()
		mock.ExpectQuery("select id,nickname,created,Name from users").WillReturnRows(
			sqlmock.NewRows(cols).AddRow(1, "Al", now, "Alice").AddRow(2, nil, now, "Bob"))
		var rows []Row
		err := NewSqlConnFromDB(db).QueryRows(&rows, "select "+strings.Join(cols, ",")+" from users")
		require.NoError(t, err)
		require.Len(t, rows, 2)
		require.Nil(t, rows[0].Audit)
		require.Equal(t, 1, rows[0].ID)
		require.Equal(t, sql.NullString{String: "Al", Valid: true}, rows[0].NullString)
		require.Equal(t, now, rows[0].Time)
		require.Equal(t, "Alice", rows[0].Name)
		require.False(t, rows[1].Valid)
		require.Equal(t, "Bob", rows[1].Name)
	})
}

func TestBuilderPrivateEmbeddedPointer(t *testing.T) {
	type base struct {
		ID int `db:"id"`
	}
	type row struct{ *base }
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		conn := NewSqlConnFromDB(db)
		cols := builder.RawFieldNames(row{}, true)
		mock.ExpectQuery("select id").WillReturnRows(sqlmock.NewRows(cols).AddRow(1))
		var dst row
		require.ErrorIs(t, conn.QueryRow(&dst, "select id"), ErrNotSettable)
		dst.base = &base{}
		mock.ExpectQuery("select id").WillReturnRows(sqlmock.NewRows(cols).AddRow(2))
		require.NoError(t, conn.QueryRow(&dst, "select id"))
		require.Equal(t, 2, dst.ID)
	})
}

func TestBuilderDuplicateColumns(t *testing.T) {
	type Base struct {
		ID int `db:"id"`
	}
	type Row struct {
		Base
		ID int `db:"id"`
	}
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		var dst Row
		cols := builder.RawFieldNames(dst, true)
		mock.ExpectQuery("select id,id").WillReturnRows(sqlmock.NewRows(cols).AddRow(1, 2))
		require.NoError(t, NewSqlConnFromDB(db).QueryRow(&dst, "select "+strings.Join(cols, ",")))
		require.Equal(t, 1, dst.Base.ID)
		require.Equal(t, 2, dst.ID)
	})
}

func TestMixedColumnsPostgres(t *testing.T) {
	type Row struct {
		ID   int `db:"id"`
		Name string
		URL  string
		Url  string
	}
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		var row Row
		mock.ExpectQuery("select id,Name,url").WillReturnRows(
			sqlmock.NewRows([]string{"id", "name", "url"}).AddRow(1, "Alice", "ambiguous"))
		require.NoError(t, NewSqlConnFromDB(db).QueryRowPartial(&row, "select id,Name,url"))
		require.Equal(t, Row{ID: 1, Name: "Alice"}, row)
	})
}

func TestQueryRowsPartialRepeatedColumns(t *testing.T) {
	type Base struct {
		ID int `db:"id"`
	}
	type Row struct {
		*Base
		ID   int `db:"id"`
		Name string
	}
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		conn := NewSqlConnFromDB(db)
		mock.ExpectQuery("select id,name,id").WillReturnRows(sqlmock.NewRows([]string{"id", "name", "id"}).
			AddRow(1, "Alice", 2).AddRow(3, "Bob", 4))
		var rows []Row
		require.NoError(t, conn.QueryRowsPartial(&rows, "select id,name,id"))
		require.Equal(t, []Row{{Base: &Base{ID: 1}, ID: 2, Name: "Alice"}, {Base: &Base{ID: 3}, ID: 4, Name: "Bob"}}, rows)

		// A narrower projection of the cached type keeps last-field precedence.
		mock.ExpectQuery("select id").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5))
		var dst Row
		require.NoError(t, conn.QueryRowPartial(&dst, "select id"))
		require.Equal(t, Row{Base: &Base{}, ID: 5}, dst)
	})
}

func TestQueryRowRecursiveEmbedding(t *testing.T) {
	type Recursive struct {
		*Recursive
		ID int `db:"id"`
	}
	type Ignored struct {
		*Ignored `db:"-"`
		ID       int `db:"id"`
	}
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		conn := NewSqlConnFromDB(db)
		mock.ExpectQuery("select id").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
		require.ErrorIs(t, conn.QueryRow(&Recursive{}, "select id"), ErrUnsupportedValueType)
		mock.ExpectQuery("select id").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
		var dst Ignored
		require.NoError(t, conn.QueryRow(&dst, "select id"))
		require.Equal(t, Ignored{ID: 2}, dst)
	})
}
