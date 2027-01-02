package sqlx

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/breaker"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/logx/logtest"
	"github.com/zeromicro/go-zero/core/stores/dbtest"
)

var errMockedPlaceholder = errors.New("placeholder")

func TestStmt_exec(t *testing.T) {
	tests := []struct {
		name         string
		query        string
		args         []any
		delay        bool
		hasError     bool
		err          error
		lastInsertId int64
		rowsAffected int64
	}{
		{
			name:         "normal",
			query:        "select user from users where id=?",
			args:         []any{1},
			lastInsertId: 1,
			rowsAffected: 2,
		},
		{
			name:     "exec error",
			query:    "select user from users where id=?",
			args:     []any{1},
			hasError: true,
			err:      errors.New("exec"),
		},
		{
			name:     "exec more args error",
			query:    "select user from users where id=? and name=?",
			args:     []any{1},
			hasError: true,
			err:      errors.New("exec"),
		},
		{
			name:         "slowcall",
			query:        "select user from users where id=?",
			args:         []any{1},
			delay:        true,
			lastInsertId: 1,
			rowsAffected: 2,
		},
	}

	for _, test := range tests {
		test := test
		fns := []func(args ...any) (sql.Result, error){
			func(args ...any) (sql.Result, error) {
				return sqlRunner{}.exec(context.Background(), &mockedSessionConn{
					lastInsertId: test.lastInsertId,
					rowsAffected: test.rowsAffected,
					err:          test.err,
					delay:        test.delay,
				}, test.query, args...)
			},
			func(args ...any) (sql.Result, error) {
				return sqlRunner{}.execStmt(context.Background(), &mockedStmtConn{
					lastInsertId: test.lastInsertId,
					rowsAffected: test.rowsAffected,
					err:          test.err,
					delay:        test.delay,
				}, test.query, args...)
			},
		}

		for _, fn := range fns {
			fn := fn
			t.Run(test.name, func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					res, err := fn(test.args...)
					if test.hasError {
						assert.NotNil(t, err)
						return
					}

					assert.Nil(t, err)
					lastInsertId, err := res.LastInsertId()
					assert.Nil(t, err)
					assert.Equal(t, test.lastInsertId, lastInsertId)
					rowsAffected, err := res.RowsAffected()
					assert.Nil(t, err)
					assert.Equal(t, test.rowsAffected, rowsAffected)
				})
			})
		}
	}
}

func TestStmt_query(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		args     []any
		delay    bool
		hasError bool
		err      error
	}{
		{
			name:  "normal",
			query: "select user from users where id=?",
			args:  []any{1},
		},
		{
			name:     "query error",
			query:    "select user from users where id=?",
			args:     []any{1},
			hasError: true,
			err:      errors.New("exec"),
		},
		{
			name:     "query more args error",
			query:    "select user from users where id=? and name=?",
			args:     []any{1},
			hasError: true,
			err:      errors.New("exec"),
		},
		{
			name:  "slowcall",
			query: "select user from users where id=?",
			args:  []any{1},
			delay: true,
		},
	}

	for _, test := range tests {
		test := test
		fns := []func(args ...any) error{
			func(args ...any) error {
				return sqlRunner{}.query(context.Background(), &mockedSessionConn{
					err:   test.err,
					delay: test.delay,
				}, func(rows *sql.Rows) error {
					return nil
				}, test.query, args...)
			},
			func(args ...any) error {
				return sqlRunner{}.queryStmt(context.Background(), &mockedStmtConn{
					err:   test.err,
					delay: test.delay,
				}, func(rows *sql.Rows) error {
					return nil
				}, test.query, args...)
			},
		}

		for _, fn := range fns {
			fn := fn
			t.Run(test.name, func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					err := fn(test.args...)
					if test.hasError {
						assert.NotNil(t, err)
						return
					}

					assert.NotNil(t, err)
				})
			})
		}
	}
}

func TestSetSlowThreshold(t *testing.T) {
	defer SetSlowThreshold(slowThreshold.Load())
	assert.Equal(t, defaultSlowThreshold, slowThreshold.Load())
	SetSlowThreshold(time.Second)
	assert.Equal(t, time.Second, slowThreshold.Load())
}

func TestDisableLog(t *testing.T) {
	assert.True(t, logSql.True())
	assert.True(t, logSlowSql.True())
	defer func() {
		logSql.Set(true)
		logSlowSql.Set(true)
	}()

	DisableLog()
	assert.False(t, logSql.True())
	assert.False(t, logSlowSql.True())
}

func TestDisableStmtLog(t *testing.T) {
	assert.True(t, logSql.True())
	assert.True(t, logSlowSql.True())
	defer func() {
		logSql.Set(true)
		logSlowSql.Set(true)
	}()

	DisableStmtLog()
	assert.False(t, logSql.True())
	assert.True(t, logSlowSql.True())
}

func TestNilGuard(t *testing.T) {
	assert.True(t, logSql.True())
	assert.True(t, logSlowSql.True())
	defer func() {
		logSql.Set(true)
		logSlowSql.Set(true)
	}()

	DisableLog()
	guard := sqlRunner{}.newGuard("any")
	assert.Nil(t, guard.start("foo", "bar"))
	guard.finish(context.Background(), nil)
	assert.Equal(t, nilGuard{}, guard)
}

func TestStmtBreaker(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectPrepare("any")

		conn := NewSqlConnFromDB(db)
		stmt, err := conn.Prepare("any")
		assert.NoError(t, err)

		var val struct {
			Foo int
			Bar string
		}
		for i := 0; i < 1000; i++ {
			row := sqlmock.NewRows([]string{"foo"}).AddRow("bar")
			mock.ExpectQuery("any").WillReturnRows(row)
			err := stmt.QueryRow(&val)
			assert.Error(t, err)
			assert.NotErrorIs(t, err, breaker.ErrServiceUnavailable)
		}
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectPrepare("any")
		conn := NewSqlConnFromDB(db)
		stmt, err := conn.Prepare("any")
		assert.NoError(t, err)

		for i := 0; i < 1000; i++ {
			assert.Error(t, conn.Transact(func(session Session) error {
				return nil
			}))
		}

		var breakerTriggered bool
		for i := 0; i < 1000; i++ {
			_, err = stmt.Exec("any")
			if errors.Is(err, breaker.ErrServiceUnavailable) {
				breakerTriggered = true
				break
			}
		}
		assert.True(t, breakerTriggered)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectPrepare("any")
		conn := NewSqlConnFromDB(db)
		stmt, err := conn.Prepare("any")
		assert.NoError(t, err)

		for i := 0; i < 1000; i++ {
			assert.Error(t, conn.Transact(func(session Session) error {
				return nil
			}))
		}

		var breakerTriggered bool
		for i := 0; i < 1000; i++ {
			err = stmt.QueryRows(&struct{}{}, "any")
			if errors.Is(err, breaker.ErrServiceUnavailable) {
				breakerTriggered = true
				break
			}
		}
		assert.True(t, breakerTriggered)
	})
}

func TestQueryRowsScanTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
			rows := sqlmock.NewRows([]string{"foo"}).AddRow("first").AddRow("second")
			mock.ExpectQuery("any").WillReturnRows(rows)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			conn := NewSqlConnFromDB(db).(*commonSqlConn)
			var values []struct{ Foo string }
			err := conn.queryRows(ctx, func(result *sql.Rows) error {
				return unmarshalRows(&values, slowRows{result, ctx}, true)
			}, "any")
			assert.ErrorIs(t, err, context.DeadlineExceeded)
			if assert.Len(t, values, 1) {
				assert.Equal(t, "first", values[0].Foo)
			}
		})
	})
}

type slowRows struct {
	*sql.Rows
	ctx context.Context
}

func (r slowRows) Scan(dest ...any) error {
	if err := r.Rows.Scan(dest...); err != nil {
		return err
	}
	// Expire the query between rows, after Scan releases its read lock.
	<-r.ctx.Done()
	synctest.Wait()
	return nil
}

type mockedSessionConn struct {
	lastInsertId int64
	rowsAffected int64
	err          error
	delay        bool
}

func (m *mockedSessionConn) Exec(query string, args ...any) (sql.Result, error) {
	return m.ExecContext(context.Background(), query, args...)
}

func (m *mockedSessionConn) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if m.delay {
		time.Sleep(defaultSlowThreshold + time.Millisecond)
	}
	return mockedResult{
		lastInsertId: m.lastInsertId,
		rowsAffected: m.rowsAffected,
	}, m.err
}

func (m *mockedSessionConn) Query(query string, args ...any) (*sql.Rows, error) {
	return m.QueryContext(context.Background(), query, args...)
}

func (m *mockedSessionConn) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if m.delay {
		time.Sleep(defaultSlowThreshold + time.Millisecond)
	}

	err := errMockedPlaceholder
	if m.err != nil {
		err = m.err
	}
	return new(sql.Rows), err
}

type mockedStmtConn struct {
	lastInsertId int64
	rowsAffected int64
	err          error
	delay        bool
}

func (m *mockedStmtConn) Exec(args ...any) (sql.Result, error) {
	return m.ExecContext(context.Background(), args...)
}

func (m *mockedStmtConn) ExecContext(_ context.Context, _ ...any) (sql.Result, error) {
	if m.delay {
		time.Sleep(defaultSlowThreshold + time.Millisecond)
	}
	return mockedResult{
		lastInsertId: m.lastInsertId,
		rowsAffected: m.rowsAffected,
	}, m.err
}

func (m *mockedStmtConn) Query(args ...any) (*sql.Rows, error) {
	return m.QueryContext(context.Background(), args...)
}

func (m *mockedStmtConn) QueryContext(_ context.Context, _ ...any) (*sql.Rows, error) {
	if m.delay {
		time.Sleep(defaultSlowThreshold + time.Millisecond)
	}

	err := errMockedPlaceholder
	if m.err != nil {
		err = m.err
	}
	return new(sql.Rows), err
}

type mockedResult struct {
	lastInsertId int64
	rowsAffected int64
}

func (m mockedResult) LastInsertId() (int64, error) {
	return m.lastInsertId, nil
}

func (m mockedResult) RowsAffected() (int64, error) {
	return m.rowsAffected, nil
}

func TestLoggedStmtKeepsColons(t *testing.T) {
	logx.SetLevel(logx.InfoLevel)
	t.Cleanup(logx.Disable)
	logs := logtest.NewCollector(t)

	const (
		query     = "update t set tags=$1::jsonb, n=@n:=$2"
		formatted = "update t set tags='{}'::jsonb, n=@n:=7"
	)

	for name, opts := range map[string][]SqlOption{
		"log":      nil,
		"deferred": {WithoutStmtLog()},
	} {
		t.Run(name, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			assert.NoError(t, err)
			defer func() { _ = db.Close() }()
			conn := NewSqlConnFromDB(db, opts...)

			// return errors to have the statements logged with deferred formatting as well
			check := func(err error) {
				t.Helper()
				assert.ErrorIs(t, err, errMockedPlaceholder)
				assert.Contains(t, logs.String(), "stmt: "+formatted+",")
				logs.Reset()
			}

			var n int
			mock.ExpectExec(query).WithArgs("{}", 7).WillReturnError(errMockedPlaceholder)
			_, err = conn.Exec(query, "{}", 7)
			check(err)

			mock.ExpectQuery(query).WithArgs("{}", 7).WillReturnError(errMockedPlaceholder)
			check(conn.QueryRow(&n, query, "{}", 7))

			prep := mock.ExpectPrepare(query)
			prep.ExpectExec().WithArgs("{}", 7).WillReturnError(errMockedPlaceholder)
			prep.ExpectQuery().WithArgs("{}", 7).WillReturnError(errMockedPlaceholder)
			stmt, err := conn.Prepare(query)
			if assert.NoError(t, err) {
				defer func() { _ = stmt.Close() }()
				_, err = stmt.Exec("{}", 7)
				check(err)
				check(stmt.QueryRow(&n, "{}", 7))
			}

			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
