package sqlx

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/stores/dbtest"
)

type embeddedLower struct {
	Value int64 `db:"value"`
}

type EmbeddedUpper struct {
	Value int64 `db:"value"`
}

type embeddedUntagged struct {
	Value int64
}

func TestUnmarshalRowEmbeddedPointerToUnexportedStruct(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		rs := sqlmock.NewRows([]string{"name", "value"}).FromCSVString("first,3")
		mock.ExpectQuery("select (.+) from users").WillReturnRows(rs)
		var row struct {
			Name string `db:"name"`
			*embeddedLower
		}
		err := query(context.Background(), db, func(rows *sql.Rows) error {
			return unmarshalRow(&row, rows, true)
		}, "select name, value from users")
		require.Error(t, err)
		require.ErrorIs(t, err, ErrUnexportedEmbeddedPointer)
		require.Contains(t, err.Error(), "cannot set embedded pointer to unexported struct")
	})
}

func TestUnmarshalRowEmbeddedPointerToUnexportedStructPreallocated(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		rs := sqlmock.NewRows([]string{"name", "value"}).FromCSVString("first,3")
		mock.ExpectQuery("select (.+) from users").WillReturnRows(rs)
		row := struct {
			Name string `db:"name"`
			*embeddedLower
		}{
			embeddedLower: &embeddedLower{},
		}
		err := query(context.Background(), db, func(rows *sql.Rows) error {
			return unmarshalRow(&row, rows, true)
		}, "select name, value from users")
		require.NoError(t, err)
		require.Equal(t, "first", row.Name)
		require.Equal(t, int64(3), row.Value)
	})
}

func TestUnmarshalRowEmbeddedPointerToExportedStruct(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		rs := sqlmock.NewRows([]string{"name", "value"}).FromCSVString("first,3")
		mock.ExpectQuery("select (.+) from users").WillReturnRows(rs)
		var row struct {
			Name string `db:"name"`
			*EmbeddedUpper
		}
		err := query(context.Background(), db, func(rows *sql.Rows) error {
			return unmarshalRow(&row, rows, true)
		}, "select name, value from users")
		require.NoError(t, err)
		require.Equal(t, "first", row.Name)
		require.NotNil(t, row.EmbeddedUpper)
		require.Equal(t, int64(3), row.Value)
	})
}

func TestUnmarshalRowEmbeddedUnexportedStructWithoutTags(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		rs := sqlmock.NewRows([]string{"name", "value"}).FromCSVString("first,3")
		mock.ExpectQuery("select (.+) from users").WillReturnRows(rs)
		var row struct {
			Name string `db:"name"`
			*embeddedUntagged
		}
		err := query(context.Background(), db, func(rows *sql.Rows) error {
			return unmarshalRow(&row, rows, true)
		}, "select name, value from users")
		require.NoError(t, err)
		require.Equal(t, "first", row.Name)
	})
}

func TestUnmarshalRowEmbeddedUnexportedStructWithoutTagsSingleColumn(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		rs := sqlmock.NewRows([]string{"name"}).FromCSVString("first")
		mock.ExpectQuery("select (.+) from users").WillReturnRows(rs)
		var row struct {
			Name string `db:"name"`
			*embeddedUntagged
		}
		err := query(context.Background(), db, func(rows *sql.Rows) error {
			return unmarshalRow(&row, rows, true)
		}, "select name from users")
		require.NoError(t, err)
		require.Equal(t, "first", row.Name)
	})
}

func TestUnmarshalRowEmbeddedUntaggedUnexportedPositional(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		rs := sqlmock.NewRows([]string{"value"}).FromCSVString("3")
		mock.ExpectQuery("select (.+) from users").WillReturnRows(rs)
		var row struct {
			*embeddedUntagged
		}
		err := query(context.Background(), db, func(rows *sql.Rows) error {
			return unmarshalRow(&row, rows, true)
		}, "select value from users")
		require.ErrorIs(t, err, ErrNotMatchDestination)
	})
}
