package sqlx

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/stores/dbtest"
)

func TestUnmarshalRowsColumnBindings(t *testing.T) {
	type row struct {
		ID   int64   `db:"id"`
		Name *string `db:"name,omitempty"`
	}

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		read := func(rs *sqlmock.Rows, strict bool) ([]*row, error) {
			mock.ExpectQuery("select").WillReturnRows(rs)
			var result []*row
			err := query(context.Background(), db, func(rows *sql.Rows) error {
				return unmarshalRows(&result, rows, strict)
			}, "select")
			return result, err
		}

		got, err := read(sqlmock.NewRows([]string{"name", "extra", "id"}).
			AddRow("first", 1, 10).AddRow(nil, 2, 20).AddRow("last", 3, 30), true)
		require.NoError(t, err)
		require.Len(t, got, 3)
		require.EqualValues(t, 10, got[0].ID)
		require.Equal(t, "first", *got[0].Name)
		require.Nil(t, got[1].Name)
		require.Equal(t, "last", *got[2].Name)

		// A new result set can project the same type in a different order.
		got, err = read(sqlmock.NewRows([]string{"id", "name"}).AddRow(40, "next"), true)
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.EqualValues(t, 40, got[0].ID)
		require.Equal(t, "next", *got[0].Name)

		got, err = read(sqlmock.NewRows([]string{"id"}).AddRow(1).AddRow(2), false)
		require.NoError(t, err)
		require.Len(t, got, 2)
		require.NotNil(t, got[0].Name)
		require.NotNil(t, got[1].Name)
		require.NotSame(t, got[0].Name, got[1].Name)

		_, err = read(sqlmock.NewRows([]string{"id"}), true)
		require.NoError(t, err)
		_, err = read(sqlmock.NewRows([]string{"id"}).AddRow(1), true)
		require.ErrorIs(t, err, ErrNotMatchDestination)
	})
}

func TestUnmarshalRowsPositionalPointers(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		rs := sqlmock.NewRows([]string{"first", "second"}).
			AddRow(1, "one").AddRow(2, "two").AddRow(nil, "invalid")
		mock.ExpectQuery("select").WillReturnRows(rs)
		var result []struct {
			ID   *int64
			Name string
		}
		err := query(context.Background(), db, func(rows *sql.Rows) error {
			return unmarshalRows(&result, rows, true)
		}, "select")
		// Unlike tagged pointer fields, positional pointers scan into the pointee.
		require.Error(t, err)
		require.Len(t, result, 2)
		require.EqualValues(t, 1, *result[0].ID)
		require.EqualValues(t, 2, *result[1].ID)
	})
}

type benchRow struct {
	ID      int64  `db:"id"`
	Name    string `db:"name"`
	Email   string `db:"email"`
	Status  int64  `db:"status"`
	Version int64  `db:"version"`
	Address string `db:"address"`
	Phone   string `db:"phone"`
	Note    string `db:"note"`
}

// Isolate mapping overhead from driver conversions and database I/O.
type benchRows struct {
	columns   []string
	remaining int
}

func (r *benchRows) Columns() ([]string, error) { return r.columns, nil }
func (r *benchRows) Err() error                 { return nil }
func (r *benchRows) Next() bool {
	r.remaining--
	return r.remaining >= 0
}
func (r *benchRows) Scan(...any) error { return nil }

func BenchmarkUnmarshalStructRows(b *testing.B) {
	for _, tc := range []struct {
		name  string
		count int
	}{
		{"one", 1}, {"hundred", 100}, {"thousand", 1000},
	} {
		b.Run(tc.name, func(b *testing.B) {
			rows := &benchRows{columns: []string{"name", "id", "email", "status", "version", "address", "phone", "note"}}
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				rows.remaining = tc.count
				var dst []benchRow
				if err := unmarshalRows(&dst, rows, true); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
