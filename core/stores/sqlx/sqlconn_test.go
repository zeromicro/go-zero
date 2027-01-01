package sqlx

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/breaker"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/logx/logtest"
	"github.com/zeromicro/go-zero/core/stores/dbtest"
	"github.com/zeromicro/go-zero/core/syncx"
	"github.com/zeromicro/go-zero/core/trace/tracetest"
)

const mockedDatasource = "sqlmock"

func init() {
	logx.Disable()
}

func TestSqlConn(t *testing.T) {
	me := tracetest.NewInMemoryExporter(t)
	mock := newMockConn(t)
	mock.ExpectPrepare("any").WillReturnError(assert.AnError)
	mock.ExpectQuery("any").WillReturnRows(sqlmock.NewRows([]string{"foo"}))
	conn := NewMysql(mockedDatasource)
	db, err := conn.RawDB()
	assert.Nil(t, err)
	rawConn := NewSqlConnFromDB(db, withMysqlAcceptable())
	badConn := NewMysql("badsql")
	_, err = conn.Exec("any", "value")
	assert.NotNil(t, err)
	_, err = badConn.Exec("any", "value")
	assert.NotNil(t, err)
	_, err = rawConn.Prepare("any")
	assert.NotNil(t, err)
	_, err = badConn.Prepare("any")
	assert.NotNil(t, err)
	var val string
	assert.NotNil(t, conn.QueryRow(&val, "any"))
	assert.NotNil(t, badConn.QueryRow(&val, "any"))
	assert.NotNil(t, conn.QueryRowPartial(&val, "any"))
	assert.NotNil(t, badConn.QueryRowPartial(&val, "any"))
	assert.NotNil(t, conn.QueryRows(&val, "any"))
	assert.NotNil(t, badConn.QueryRows(&val, "any"))
	assert.NotNil(t, conn.QueryRowsPartial(&val, "any"))
	assert.NotNil(t, badConn.QueryRowsPartial(&val, "any"))
	assert.NotNil(t, conn.Transact(func(session Session) error {
		return nil
	}))
	assert.NotNil(t, badConn.Transact(func(session Session) error {
		return nil
	}))
	assert.Equal(t, 14, len(me.GetSpans()))
}

func TestSqlConn_RawDB(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		rows := sqlmock.NewRows([]string{"foo"}).AddRow("bar")
		mock.ExpectQuery("any").WillReturnRows(rows)
		conn := NewSqlConnFromDB(db)
		var val string
		assert.NoError(t, conn.QueryRow(&val, "any"))
		assert.Equal(t, "bar", val)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		rows := sqlmock.NewRows([]string{"foo"}).AddRow("bar")
		mock.ExpectQuery("any").WillReturnRows(rows)
		conn := NewSqlConnFromDB(db)
		var val string
		assert.NoError(t, conn.QueryRowPartial(&val, "any"))
		assert.Equal(t, "bar", val)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		rows := sqlmock.NewRows([]string{"any"}).AddRow("foo").AddRow("bar")
		mock.ExpectQuery("any").WillReturnRows(rows)
		conn := NewSqlConnFromDB(db)
		var vals []string
		assert.NoError(t, conn.QueryRows(&vals, "any"))
		assert.ElementsMatch(t, []string{"foo", "bar"}, vals)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		rows := sqlmock.NewRows([]string{"any"}).AddRow("foo").AddRow("bar")
		mock.ExpectQuery("any").WillReturnRows(rows)
		conn := NewSqlConnFromDB(db)
		var vals []string
		assert.NoError(t, conn.QueryRowsPartial(&vals, "any"))
		assert.ElementsMatch(t, []string{"foo", "bar"}, vals)
	})
}

func TestSqlConn_Errors(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		conn := NewSqlConnFromDB(db)
		conn.(*commonSqlConn).connProv = func(ctx context.Context) (*sql.DB, error) {
			return nil, errors.New("error")
		}
		_, err := conn.Prepare("any")
		assert.Error(t, err)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectExec("any").WillReturnError(breaker.ErrServiceUnavailable)
		conn := NewSqlConnFromDB(db)
		_, err := conn.Exec("any")
		assert.Error(t, err)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectPrepare("any").WillReturnError(breaker.ErrServiceUnavailable)
		conn := NewSqlConnFromDB(db)
		_, err := conn.Prepare("any")
		assert.Error(t, err)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectBegin()
		mock.ExpectRollback()
		conn := NewSqlConnFromDB(db)
		err := conn.Transact(func(session Session) error {
			return breaker.ErrServiceUnavailable
		})
		assert.Equal(t, breaker.ErrServiceUnavailable, err)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectQuery("any").WillReturnError(breaker.ErrServiceUnavailable)
		conn := NewSqlConnFromDB(db)
		var vals []string
		err := conn.QueryRows(&vals, "any")
		assert.Equal(t, breaker.ErrServiceUnavailable, err)
	})
}

func TestConfigSqlConn(t *testing.T) {
	mock := newMockConn(t)
	mock.ExpectPrepare("any").WillReturnError(assert.AnError)
	mock.ExpectQuery("any").WillReturnRows(sqlmock.NewRows([]string{"foo"}))

	conf := SqlConf{DataSource: mockedDatasource, DriverName: mysqlDriverName}
	conn := MustNewConn(conf, withMysqlAcceptable())

	_, err := conn.Exec("any", "value")
	assert.NotNil(t, err)
	_, err = conn.Prepare("any")
	assert.NotNil(t, err)

	var val string
	assert.NotNil(t, conn.QueryRow(&val, "any"))
	assert.NotNil(t, conn.QueryRowPartial(&val, "any"))
	assert.NotNil(t, conn.QueryRows(&val, "any"))
	assert.NotNil(t, conn.QueryRowsPartial(&val, "any"))
}

func TestConfigSqlConnStatement(t *testing.T) {
	mock := newMockConn(t)

	mock.ExpectPrepare("any")
	mock.ExpectExec("any").WillReturnResult(sqlmock.NewResult(2, 3))
	mock.ExpectPrepare("any")
	row := sqlmock.NewRows([]string{"foo"}).AddRow("bar")
	mock.ExpectQuery("any").WillReturnRows(row)

	conf := SqlConf{DataSource: mockedDatasource, DriverName: mysqlDriverName}
	conn := MustNewConn(conf, withMysqlAcceptable())
	stmt, err := conn.Prepare("any")
	assert.NoError(t, err)

	res, err := stmt.Exec()
	assert.NoError(t, err)
	lastInsertID, err := res.LastInsertId()
	assert.NoError(t, err)
	assert.Equal(t, int64(2), lastInsertID)
	rowsAffected, err := res.RowsAffected()
	assert.NoError(t, err)
	assert.Equal(t, int64(3), rowsAffected)

	stmt, err = conn.Prepare("any")
	assert.NoError(t, err)

	var val string
	err = stmt.QueryRow(&val)
	assert.NoError(t, err)
	assert.Equal(t, "bar", val)

	mock.ExpectPrepare("any")
	rows := sqlmock.NewRows([]string{"any"}).AddRow("foo").AddRow("bar")
	mock.ExpectQuery("any").WillReturnRows(rows)

	stmt, err = conn.Prepare("any")
	assert.NoError(t, err)

	var vals []string
	assert.NoError(t, stmt.QueryRowsPartial(&vals))
	assert.ElementsMatch(t, []string{"foo", "bar"}, vals)
}

func TestConfigSqlConnQuery(t *testing.T) {
	mock := newMockConn(t)

	t.Run("QueryRow", func(t *testing.T) {
		mock.ExpectQuery("any").WillReturnRows(sqlmock.NewRows([]string{"foo"}).AddRow("bar"))
		conf := SqlConf{DataSource: mockedDatasource, DriverName: mysqlDriverName}
		conn := MustNewConn(conf)
		var val string
		assert.NoError(t, conn.QueryRow(&val, "any"))
		assert.Equal(t, "bar", val)
	})

	t.Run("QueryRowPartial", func(t *testing.T) {
		mock.ExpectQuery("any").WillReturnRows(sqlmock.NewRows([]string{"foo"}).AddRow("bar"))
		conf := SqlConf{DataSource: mockedDatasource, DriverName: mysqlDriverName}
		conn := MustNewConn(conf)
		var val string
		assert.NoError(t, conn.QueryRowPartial(&val, "any"))
		assert.Equal(t, "bar", val)
	})

	t.Run("QueryRows", func(t *testing.T) {
		mock.ExpectQuery("any").WillReturnRows(sqlmock.NewRows([]string{"any"}).AddRow("foo").AddRow("bar"))
		conf := SqlConf{DataSource: mockedDatasource, DriverName: mysqlDriverName}
		conn := MustNewConn(conf)
		var vals []string
		assert.NoError(t, conn.QueryRows(&vals, "any"))
		assert.ElementsMatch(t, []string{"foo", "bar"}, vals)
	})

	t.Run("QueryRowsPartial", func(t *testing.T) {
		mock.ExpectQuery("any").WillReturnRows(sqlmock.NewRows([]string{"any"}).AddRow("foo").AddRow("bar"))
		conf := SqlConf{DataSource: mockedDatasource, DriverName: mysqlDriverName}
		conn := MustNewConn(conf)
		var vals []string
		assert.NoError(t, conn.QueryRowsPartial(&vals, "any"))
		assert.ElementsMatch(t, []string{"foo", "bar"}, vals)
	})
}

func TestConfigSqlConnErr(t *testing.T) {
	t.Run("panic on empty config", func(t *testing.T) {
		original := logx.ExitOnFatal.True()
		logx.ExitOnFatal.Set(false)
		defer logx.ExitOnFatal.Set(original)

		assert.Panics(t, func() {
			MustNewConn(SqlConf{})
		})
	})
	t.Run("on error", func(t *testing.T) {
		conf := SqlConf{DataSource: mockedDatasource, DriverName: mysqlDriverName}
		conn := MustNewConn(conf)
		conn.(*commonSqlConn).connProv = func(ctx context.Context) (*sql.DB, error) {
			return nil, errors.New("error")
		}
		_, err := conn.Prepare("any")
		assert.Error(t, err)
	})
}

func TestStatement(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectPrepare("any").WillBeClosed()

		conn := NewSqlConnFromDB(db)
		stmt, err := conn.Prepare("any")
		assert.NoError(t, err)
		assert.NoError(t, stmt.Close())
	})

	dbtest.RunTxTest(t, func(tx *sql.Tx, mock sqlmock.Sqlmock) {
		mock.ExpectPrepare("any").WillBeClosed()

		stmt, err := tx.Prepare("any")
		assert.NoError(t, err)
		st := statement{
			query: "foo",
			stmt:  stmt,
			brk:   breaker.NopBreaker(),
		}
		assert.NoError(t, st.Close())
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectPrepare("any")
		mock.ExpectExec("any").WillReturnResult(sqlmock.NewResult(2, 3))

		conn := NewSqlConnFromDB(db)
		stmt, err := conn.Prepare("any")
		assert.NoError(t, err)
		res, err := stmt.Exec()
		assert.NoError(t, err)
		lastInsertID, err := res.LastInsertId()
		assert.NoError(t, err)
		assert.Equal(t, int64(2), lastInsertID)
		rowsAffected, err := res.RowsAffected()
		assert.NoError(t, err)
		assert.Equal(t, int64(3), rowsAffected)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectPrepare("any")
		row := sqlmock.NewRows([]string{"foo"}).AddRow("bar")
		mock.ExpectQuery("any").WillReturnRows(row)

		conn := NewSqlConnFromDB(db)
		stmt, err := conn.Prepare("any")
		assert.NoError(t, err)

		var val string
		err = stmt.QueryRow(&val)
		assert.NoError(t, err)
		assert.Equal(t, "bar", val)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectPrepare("any")
		row := sqlmock.NewRows([]string{"foo"}).AddRow("bar")
		mock.ExpectQuery("any").WillReturnRows(row)

		conn := NewSqlConnFromDB(db)
		stmt, err := conn.Prepare("any")
		assert.NoError(t, err)

		var val string
		err = stmt.QueryRowPartial(&val)
		assert.NoError(t, err)
		assert.Equal(t, "bar", val)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectPrepare("any")
		rows := sqlmock.NewRows([]string{"any"}).AddRow("foo").AddRow("bar")
		mock.ExpectQuery("any").WillReturnRows(rows)

		conn := NewSqlConnFromDB(db)
		stmt, err := conn.Prepare("any")
		assert.NoError(t, err)

		var vals []string
		assert.NoError(t, stmt.QueryRows(&vals))
		assert.ElementsMatch(t, []string{"foo", "bar"}, vals)
	})

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		mock.ExpectPrepare("any")
		rows := sqlmock.NewRows([]string{"any"}).AddRow("foo").AddRow("bar")
		mock.ExpectQuery("any").WillReturnRows(rows)

		conn := NewSqlConnFromDB(db)
		stmt, err := conn.Prepare("any")
		assert.NoError(t, err)

		var vals []string
		assert.NoError(t, stmt.QueryRowsPartial(&vals))
		assert.ElementsMatch(t, []string{"foo", "bar"}, vals)
	})
}

func TestBreakerWithFormatError(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		conn := NewSqlConnFromDB(db, withMysqlAcceptable())
		for i := 0; i < 1000; i++ {
			var val string
			if !assert.NotEqual(t, breaker.ErrServiceUnavailable,
				conn.QueryRow(&val, "any ?, ?", "foo")) {
				break
			}
		}
	})
}

func TestBreakerWithScanError(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		conn := NewSqlConnFromDB(db, withMysqlAcceptable())
		for i := 0; i < 1000; i++ {
			rows := sqlmock.NewRows([]string{"foo"}).AddRow("bar")
			mock.ExpectQuery("any").WillReturnRows(rows)
			var val int
			if !assert.NotEqual(t, breaker.ErrServiceUnavailable, conn.QueryRow(&val, "any")) {
				break
			}
		}
	})
}

func TestWithAcceptable(t *testing.T) {
	var (
		acceptableErr  = errors.New("acceptable")
		acceptableErr2 = errors.New("acceptable2")
		acceptableErr3 = errors.New("acceptable3")
	)
	opts := []SqlOption{
		WithAcceptable(func(err error) bool {
			if err == nil {
				return true
			}
			return errors.Is(err, acceptableErr)
		}),
		WithAcceptable(func(err error) bool {
			if err == nil {
				return true
			}
			return errors.Is(err, acceptableErr2)
		}),
		WithAcceptable(func(err error) bool {
			if err == nil {
				return true
			}
			return errors.Is(err, acceptableErr3)
		}),
	}

	var conn = &commonSqlConn{}
	for _, opt := range opts {
		opt(conn)
	}

	assert.True(t, conn.accept(nil))
	assert.False(t, conn.accept(assert.AnError))
	assert.True(t, conn.accept(acceptableErr))
	assert.True(t, conn.accept(acceptableErr2))
	assert.True(t, conn.accept(acceptableErr3))
}

func TestProvider(t *testing.T) {
	isolateConnManager(t)

	primaryDSN := "primary:password@tcp(127.0.0.1:3306)/primary_db"
	replicasDSN := []string{
		"replica_one:pwd@tcp(localhost:3306)/replica_one",
		"replica_two:pwd@tcp(localhost:3306)/replica_two",
		"replica_three:pwd@tcp(localhost:3306)/replica_three",
	}

	primaryDB, err := connManager.GetResource(primaryDSN, func() (io.Closer, error) { return sql.Open(mysqlDriverName, primaryDSN) })
	assert.Nil(t, err)
	assert.NotNil(t, primaryDB)
	replicaOneDB, err := connManager.GetResource(replicasDSN[0], func() (io.Closer, error) { return sql.Open(mysqlDriverName, replicasDSN[0]) })
	assert.Nil(t, err)
	assert.NotNil(t, replicaOneDB)
	replicaTwoDB, err := connManager.GetResource(replicasDSN[1], func() (io.Closer, error) { return sql.Open(mysqlDriverName, replicasDSN[1]) })
	assert.Nil(t, err)
	assert.NotNil(t, replicaTwoDB)
	replicaThreeDB, err := connManager.GetResource(replicasDSN[2], func() (io.Closer, error) { return sql.Open(mysqlDriverName, replicasDSN[2]) })
	assert.Nil(t, err)
	assert.NotNil(t, replicaThreeDB)

	sc := &commonSqlConn{}
	sc.connProv = getConnProvider(sc, mysqlDriverName, primaryDSN, policyRoundRobin, nil)

	ctx := context.Background()
	db, err := sc.connProv(ctx)
	assert.Nil(t, err)
	assert.Equal(t, primaryDB, db)

	ctx = WithWrite(ctx)
	db, err = sc.connProv(ctx)
	assert.Nil(t, err)
	assert.Equal(t, primaryDB, db)

	ctx = WithReadPrimary(ctx)
	db, err = sc.connProv(ctx)
	assert.Nil(t, err)
	assert.Equal(t, primaryDB, db)

	// no mode set, should return primary
	ctx = context.Background()
	sc.connProv = getConnProvider(sc, mysqlDriverName, primaryDSN, policyRoundRobin, replicasDSN)
	db, err = sc.connProv(ctx)
	assert.Nil(t, err)
	assert.Equal(t, primaryDB, db)

	ctx = WithReadReplica(ctx)
	sc.connProv = getConnProvider(sc, mysqlDriverName, primaryDSN, policyRoundRobin, []string{replicasDSN[0]})
	db, err = sc.connProv(ctx)
	assert.Nil(t, err)
	assert.Equal(t, replicaOneDB, db)

	// default policy is round-robin
	sc.connProv = getConnProvider(sc, mysqlDriverName, primaryDSN, policyRoundRobin, replicasDSN)
	replicas := []io.Closer{replicaOneDB, replicaTwoDB, replicaThreeDB}
	for i := 0; i < len(replicasDSN); i++ {
		db, err = sc.connProv(ctx)
		assert.Nil(t, err)
		assert.Equal(t, replicas[i], db)
	}

	// random policy
	sc.connProv = getConnProvider(sc, mysqlDriverName, primaryDSN, policyRandom, replicasDSN)
	for i := 0; i < len(replicasDSN); i++ {
		db, err = sc.connProv(ctx)
		assert.Nil(t, err)
		assert.Contains(t, replicas, db)
	}

	// unknown policy
	sc.connProv = getConnProvider(sc, mysqlDriverName, primaryDSN, "unknown", replicasDSN)
	_, err = sc.connProv(ctx)
	assert.NotNil(t, err)

	// empty policy transforms to round-robin
	sc.connProv = getConnProvider(sc, mysqlDriverName, primaryDSN, "", replicasDSN)
	for i := 0; i < len(replicasDSN); i++ {
		db, err = sc.connProv(ctx)
		assert.Nil(t, err)
		assert.Equal(t, replicas[i], db)
	}
}

// Tests replacing the package-level connection manager must run serially.
func isolateConnManager(t *testing.T) {
	t.Helper()
	previous := connManager
	connManager = syncx.NewResourceManager()
	t.Cleanup(func() {
		current := connManager
		connManager = previous
		assert.NoError(t, current.Close())
	})
}

func newMockConn(t *testing.T) sqlmock.Sqlmock {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)

	// Cleanups run in reverse order: expect the close, close the manager, then verify.
	t.Cleanup(func() {
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	isolateConnManager(t)
	connManager.Inject(mockedDatasource, db)
	t.Cleanup(func() {
		mock.ExpectClose()
	})
	return mock
}

type countedArg struct{ calls int }

func (a *countedArg) Value() (driver.Value, error) {
	return int64(42), nil
}

func (a *countedArg) String() string {
	a.calls++
	return "42"
}

func TestWithoutStmtLog(t *testing.T) {
	logx.SetLevel(logx.InfoLevel)
	t.Cleanup(logx.Disable)
	logs := logtest.NewCollector(t)
	defer SetSlowThreshold(slowThreshold.Load())
	SetSlowThreshold(time.Hour)

	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		normal := NewSqlConnFromDB(db)
		quiet := NewSqlConnFromDB(db, WithoutStmtLog())

		run := func(s Session) {
			mock.ExpectExec("UPDATE users").WillReturnResult(sqlmock.NewResult(0, 1))
			_, err := s.Exec("UPDATE users SET active = 1")
			assert.NoError(t, err)

			var n int
			mock.ExpectQuery("SELECT 1").WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
			assert.NoError(t, s.QueryRow(&n, "SELECT 1"))

			prep := mock.ExpectPrepare("DELETE FROM users")
			prep.ExpectExec().WillReturnResult(sqlmock.NewResult(0, 1))
			del, err := s.Prepare("DELETE FROM users")
			if assert.NoError(t, err) {
				defer func() { _ = del.Close() }()
				_, err = del.Exec()
				assert.NoError(t, err)
			}

			prep = mock.ExpectPrepare("SELECT 2")
			prep.ExpectQuery().WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(2))
			stmt, err := s.Prepare("SELECT 2")
			if assert.NoError(t, err) {
				defer func() { _ = stmt.Close() }()
				assert.NoError(t, stmt.QueryRow(&n))
			}
		}

		checkDeferredLogging := func(conn SqlConn) {
			t.Helper()
			defer SetSlowThreshold(slowThreshold.Load())
			defer logs.Reset()

			var arg countedArg
			mock.ExpectExec("UPDATE users").WillReturnResult(sqlmock.NewResult(0, 1))
			_, err := conn.Exec("UPDATE users SET active = ?", &arg)
			assert.NoError(t, err)
			assert.Zero(t, arg.calls)
			assert.Empty(t, logs.String())

			SetSlowThreshold(-time.Second)
			mock.ExpectExec("UPDATE users").WillReturnError(errMockedPlaceholder)
			_, err = conn.Exec("UPDATE users SET active = ?", &arg)
			assert.ErrorIs(t, err, errMockedPlaceholder)
			assert.Equal(t, 1, arg.calls)
			assert.Contains(t, logs.String(), "slowcall - UPDATE users SET active = 42")
			assert.Contains(t, logs.String(), errMockedPlaceholder.Error())
		}

		checkDeferredLogging(quiet)
		_, err := quiet.Exec("UPDATE users SET active = ? WHERE id = ?", 1)
		assert.ErrorContains(t, err, "only 1 arguments provided")

		run(quiet)
		mock.ExpectBegin()
		assert.NoError(t, quiet.Transact(func(s Session) error {
			run(s)
			mock.ExpectCommit()
			return nil
		}))
		assert.Empty(t, logs.String())

		run(normal)
		assert.Contains(t, logs.String(), "sql exec: UPDATE users")
		assert.Contains(t, logs.String(), "sql query: SELECT 1")
		assert.Contains(t, logs.String(), "sql queryStmt: SELECT 2")
		assert.Contains(t, logs.String(), "sql execStmt: DELETE FROM users")

		logs.Reset()
		mock.ExpectExec("UPDATE users").WillReturnError(errMockedPlaceholder)
		_, err = quiet.Exec("UPDATE users SET active = ?", 0)
		assert.ErrorIs(t, err, errMockedPlaceholder)
		assert.Contains(t, logs.String(), "stmt: UPDATE users SET active = 0")

		logs.Reset()
		DisableStmtLog()
		defer logSql.Set(true)
		run(normal)
		assert.Empty(t, logs.String())
		checkDeferredLogging(normal)
	})
}
