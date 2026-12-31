package sqlx

import (
	"context"
	"database/sql"
	"database/sql/driver"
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
		require.Nil(t, got[0].Name)
		require.Nil(t, got[1].Name)

		_, err = read(sqlmock.NewRows([]string{"id"}), true)
		require.NoError(t, err)
		_, err = read(sqlmock.NewRows([]string{"id"}).AddRow(1), true)
		require.ErrorIs(t, err, ErrNotMatchDestination)
	})
}

func TestPartialScanOnlyAllocatesSelectedPointers(t *testing.T) {
	type Info struct {
		Name *string `db:"name"`
	}
	type row struct {
		*Info
		ID    int   `db:"id"`
		Other **int `db:"other"`
		Skip  int   `db:"-"`
	}
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		conn := NewSqlConnFromDB(db)
		mock.ExpectQuery("select").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
		var got row
		require.NoError(t, conn.QueryRowPartial(&got, "select id from t"))
		require.Equal(t, row{ID: 7}, got)

		info := &Info{}
		got.Info = info
		mock.ExpectQuery("select").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(9))
		require.NoError(t, conn.QueryRowPartial(&got, "select id from t"))
		require.Same(t, info, got.Info)
		require.Nil(t, got.Name)

		mock.ExpectQuery("select").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow(nil).AddRow(""))
		var rows []row
		require.NoError(t, conn.QueryRowsPartial(&rows, "select name from t"))
		empty := ""
		require.Equal(t, []row{{Info: &Info{}}, {Info: &Info{Name: &empty}}}, rows)

		var positional struct {
			ID    *int
			Other *string
		}
		mock.ExpectQuery("select").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(8))
		require.NoError(t, conn.QueryRowPartial(&positional, "select id from t"))
		require.Equal(t, 8, *positional.ID)
		require.Nil(t, positional.Other)
	})
}

func TestPartialScanUnexportedFields(t *testing.T) {
	type details struct {
		Name *string `db:"name"`
	}
	var got struct {
		*details
		ID  int `db:"id"`
		age int `db:"age"`
	}
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		conn := NewSqlConnFromDB(db)
		mock.ExpectQuery("select").WillReturnRows(sqlmock.NewRows([]string{"extra", "id"}).AddRow("ignored", 7))
		require.NoError(t, conn.QueryRowPartial(&got, "select extra, id from t"))
		require.Equal(t, 7, got.ID)
		require.Nil(t, got.details)

		mock.ExpectQuery("select").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("alice"))
		require.ErrorIs(t, conn.QueryRowPartial(&got, "select name from t"), ErrNotReadableValue)
		require.Nil(t, got.details)

		mock.ExpectQuery("select").WillReturnRows(sqlmock.NewRows([]string{"age"}).AddRow(21))
		require.ErrorIs(t, conn.QueryRowPartial(&got, "select age from t"), ErrNotReadableValue)
		require.Zero(t, got.age)
	})
}

func TestPartialScanPositionalExcessColumns(t *testing.T) {
	type details struct{ Name string }
	var got struct {
		*details
		ID *int
	}
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		conn := NewSqlConnFromDB(db)
		mock.ExpectQuery("select").WillReturnRows(sqlmock.NewRows([]string{"id", "extra"}).AddRow(1, 2))
		require.ErrorIs(t, conn.QueryRowPartial(&got, "select id, extra from t"), ErrNotMatchDestination)
		require.Nil(t, got.details)
		require.Nil(t, got.ID)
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

func TestUnmarshalRowDoublePointerFallback(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		scan := func(dst any, value driver.Value) {
			t.Helper()
			mock.ExpectQuery("select").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(value))
			err := query(context.Background(), db, func(rows *sql.Rows) error {
				return unmarshalRow(dst, rows, true)
			}, "select")
			require.NoError(t, err)
		}

		// Positional scans target the inner pointer and preserve the outer one.
		var id *int64
		positional := struct{ ID **int64 }{ID: &id}
		scan(&positional, int64(42))
		require.Same(t, &id, positional.ID)
		require.NotNil(t, id)
		require.EqualValues(t, 42, *id)
		scan(&positional, nil)
		require.Same(t, &id, positional.ID)
		require.Nil(t, id)

		// Tagged scans target the field itself, so NULL clears the outer pointer.
		tagged := struct {
			ID **int64 `db:"id"`
		}{ID: &id}
		scan(&tagged, int64(7))
		require.NotNil(t, tagged.ID)
		require.NotNil(t, *tagged.ID)
		require.EqualValues(t, 7, **tagged.ID)
		scan(&tagged, nil)
		require.Nil(t, tagged.ID)
	})
}

func TestUnmarshalRowsEmbeddedPointers(t *testing.T) {
	type Info struct {
		Name *string `db:"name"`
	}
	type Details struct {
		*Info
		ID int64 `db:"id"`
	}
	type row struct {
		*Details
		Active bool `db:"active"`
	}

	for _, tc := range []struct {
		name string
		rows *sqlmock.Rows
	}{
		{"full", sqlmock.NewRows([]string{"active", "name", "id"}).
			AddRow(true, "first", 1).AddRow(false, nil, 2)},
		{"partial", sqlmock.NewRows([]string{"id", "name"}).
			AddRow(1, "first").AddRow(2, nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
				mock.ExpectQuery("select").WillReturnRows(tc.rows)
				var got []row
				err := query(context.Background(), db, func(rows *sql.Rows) error {
					return unmarshalRows(&got, rows, tc.name == "full")
				}, "select")
				require.NoError(t, err)
				require.Len(t, got, 2)
				require.NotSame(t, got[0].Details, got[1].Details)
				require.NotSame(t, got[0].Info, got[1].Info)
				require.Equal(t, "first", *got[0].Name)
				require.Nil(t, got[1].Name)
				require.EqualValues(t, 1, got[0].ID)
				require.EqualValues(t, 2, got[1].ID)
				require.Equal(t, tc.name == "full", got[0].Active)
			})
		})
	}
}

func TestUnmarshalRowExistingEmbeddedPointer(t *testing.T) {
	type Info struct {
		ID int64 `db:"id"`
	}
	type row struct {
		*Info
		ID int64 `db:"id"`
	}
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectQuery("select").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(9))
		info := &Info{ID: 7}
		got := row{Info: info}
		err := query(context.Background(), db, func(rows *sql.Rows) error {
			return unmarshalRow(&got, rows, false)
		}, "select")
		require.NoError(t, err)
		require.Same(t, info, got.Info)
		require.EqualValues(t, 7, got.Info.ID)
		require.EqualValues(t, 9, got.ID)
	})
}

func TestRecursiveRowLayout(t *testing.T) {
	type Recursive struct {
		*Recursive
	}
	var rows []Recursive
	scanner := &benchRows{columns: []string{"id"}}
	require.NoError(t, unmarshalRows(&rows, scanner, true))
	scanner.remaining = 1
	require.ErrorIs(t, unmarshalRows(&rows, scanner, true), ErrUnsupportedValueType)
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
	type Identity struct {
		ID   int64  `db:"id"`
		Name string `db:"name"`
	}
	type embeddedRow struct {
		Identity
		Email   string `db:"email"`
		Status  int64  `db:"status"`
		Version int64  `db:"version"`
		Address string `db:"address"`
		Phone   string `db:"phone"`
		Note    string `db:"note"`
	}
	b.Run("flat", benchmarkRowsOf[benchRow])
	b.Run("embedded", benchmarkRowsOf[embeddedRow])
}

func benchmarkRowsOf[T any](b *testing.B) {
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
				var dst []T
				if err := unmarshalRows(&dst, rows, true); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
