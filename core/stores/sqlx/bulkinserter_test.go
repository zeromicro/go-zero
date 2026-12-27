package sqlx

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/stores/dbtest"
)

type mockedConn struct {
	query          string
	args           []any
	execErr        error
	updateCallback func(query string, args []any)
}

func (c *mockedConn) ExecCtx(_ context.Context, query string, args ...any) (sql.Result, error) {
	c.query = query
	c.args = args
	if c.updateCallback != nil {
		c.updateCallback(query, args)
	}

	return nil, c.execErr
}

func (c *mockedConn) PrepareCtx(ctx context.Context, query string) (StmtSession, error) {
	panic("implement me")
}

func (c *mockedConn) QueryRowCtx(ctx context.Context, v any, query string, args ...any) error {
	panic("implement me")
}

func (c *mockedConn) QueryRowPartialCtx(ctx context.Context, v any, query string, args ...any) error {
	panic("implement me")
}

func (c *mockedConn) QueryRowsCtx(ctx context.Context, v any, query string, args ...any) error {
	panic("implement me")
}

func (c *mockedConn) QueryRowsPartialCtx(ctx context.Context, v any, query string, args ...any) error {
	panic("implement me")
}

func (c *mockedConn) TransactCtx(ctx context.Context, fn func(context.Context, Session) error) error {
	panic("should not called")
}

func (c *mockedConn) Exec(query string, args ...any) (sql.Result, error) {
	return c.ExecCtx(context.Background(), query, args...)
}

func (c *mockedConn) Prepare(query string) (StmtSession, error) {
	panic("should not called")
}

func (c *mockedConn) QueryRow(v any, query string, args ...any) error {
	panic("should not called")
}

func (c *mockedConn) QueryRowPartial(v any, query string, args ...any) error {
	panic("should not called")
}

func (c *mockedConn) QueryRows(v any, query string, args ...any) error {
	panic("should not called")
}

func (c *mockedConn) QueryRowsPartial(v any, query string, args ...any) error {
	panic("should not called")
}

func (c *mockedConn) RawDB() (*sql.DB, error) {
	panic("should not called")
}

func (c *mockedConn) Transact(func(session Session) error) error {
	panic("should not called")
}

func TestBulkInserter(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		var conn mockedConn
		inserter, err := NewBulkInserter(&conn, `INSERT INTO classroom_dau(classroom, user, count) VALUES(?, ?, ?)`)
		assert.Nil(t, err)
		for i := 0; i < 5; i++ {
			assert.Nil(t, inserter.Insert("class_"+strconv.Itoa(i), "user_"+strconv.Itoa(i), i))
		}
		inserter.Flush()
		assert.Equal(t, `INSERT INTO classroom_dau(classroom, user, count) VALUES `+
			`('class_0', 'user_0', 0), ('class_1', 'user_1', 1), ('class_2', 'user_2', 2), `+
			`('class_3', 'user_3', 3), ('class_4', 'user_4', 4)`,
			conn.query)
		assert.Nil(t, conn.args)
	})
}

func TestBulkInserterSuffix(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		var conn mockedConn
		inserter, err := NewBulkInserter(&conn, `INSERT INTO classroom_dau(classroom, user, count) VALUES`+
			`(?, ?, ?) ON DUPLICATE KEY UPDATE is_overtime=VALUES(is_overtime)`)
		assert.Nil(t, err)
		assert.Nil(t, inserter.UpdateStmt(`INSERT INTO classroom_dau(classroom, user, count) VALUES`+
			`(?, ?, ?) ON DUPLICATE KEY UPDATE is_overtime=VALUES(is_overtime)`))
		for i := 0; i < 5; i++ {
			assert.Nil(t, inserter.Insert("class_"+strconv.Itoa(i), "user_"+strconv.Itoa(i), i))
		}
		inserter.SetResultHandler(func(result sql.Result, err error) {})
		inserter.Flush()
		assert.Equal(t, `INSERT INTO classroom_dau(classroom, user, count) VALUES `+
			`('class_0', 'user_0', 0), ('class_1', 'user_1', 1), ('class_2', 'user_2', 2), `+
			`('class_3', 'user_3', 3), ('class_4', 'user_4', 4) ON DUPLICATE KEY UPDATE is_overtime=VALUES(is_overtime)`,
			conn.query)
		assert.Nil(t, conn.args)
	})
}

func TestBulkInserterBadStatement(t *testing.T) {
	dbtest.RunTest(t, func(db *sql.DB, mock sqlmock.Sqlmock) {
		var conn mockedConn
		for _, stmt := range []string{
			"foo",
			"INSERT INTO users(name) VALUES (?",
			"INSERT INTO users(name) VALUES (?, ?)",
			"INSERT INTO users(name, age) VALUES (?)",
		} {
			_, err := NewBulkInserter(&conn, stmt)
			assert.NotNil(t, err, stmt)
		}
	})
}

func TestBulkInserter_ParseStatement(t *testing.T) {
	tests := []struct {
		name   string
		stmt   string
		args   []any
		expect string
	}{
		{
			name:   "values in table name",
			stmt:   "INSERT INTO key_values(k, v) VALUES (?, ?)",
			args:   []any{"a", 1},
			expect: "INSERT INTO key_values(k, v) VALUES ('a', 1), ('a', 1)",
		},
		{
			name:   "values in column name",
			stmt:   "INSERT INTO config(default_values) VALUES (?)",
			args:   []any{"a"},
			expect: "INSERT INTO config(default_values) VALUES ('a'), ('a')",
		},
		{
			name:   "lowercase keyword and table name starting with values",
			stmt:   "insert into values_log(a) values (?)",
			args:   []any{"a"},
			expect: "insert into values_log(a) values ('a'), ('a')",
		},
		{
			name:   "values as quoted names",
			stmt:   "INSERT INTO `values`(`values`, `it's`) VALUES (?, ?)",
			args:   []any{"a", 1},
			expect: "INSERT INTO `values`(`values`, `it's`) VALUES ('a', 1), ('a', 1)",
		},
		{
			name:   "function without variables",
			stmt:   "INSERT INTO users(name, created_at) VALUES (?, now()) ON DUPLICATE KEY UPDATE name=VALUES(name)",
			args:   []any{"a"},
			expect: "INSERT INTO users(name, created_at) VALUES ('a', now()), ('a', now()) ON DUPLICATE KEY UPDATE name=VALUES(name)",
		},
		{
			name:   "function with several arguments",
			stmt:   "INSERT INTO users(name, age) VALUES (concat(?, ', '), ?)",
			args:   []any{"a", 1},
			expect: "INSERT INTO users(name, age) VALUES (concat('a', ', '), 1), (concat('a', ', '), 1)",
		},
		{
			name:   "comma in array",
			stmt:   "INSERT INTO users(name, tags) VALUES (?, [?, 'x'])",
			args:   []any{"a", "b"},
			expect: "INSERT INTO users(name, tags) VALUES ('a', ['b', 'x']), ('a', ['b', 'x'])",
		},
		{
			name:   "apostrophe in comment",
			stmt:   "/* user's name */ INSERT INTO users(name) VALUES /* one */ (?)",
			args:   []any{"a"},
			expect: "/* user's name */ INSERT INTO users(name) VALUES ('a'), ('a')",
		},
		{
			name:   "comma in comment before values",
			stmt:   "INSERT INTO t(a,b) VALUES /* a, b */ (?, ?)",
			args:   []any{"a", 1},
			expect: "INSERT INTO t(a,b) VALUES ('a', 1), ('a', 1)",
		},
		{
			name:   "parenthesis in comment between values",
			stmt:   "INSERT INTO t(a,b) VALUES (? /* (optional */, ?)",
			args:   []any{"a", 1},
			expect: "INSERT INTO t(a,b) VALUES ('a' /* (optional */, 1), ('a' /* (optional */, 1)",
		},
		{
			name:   "comments with keyword and columns",
			stmt:   "/* values (x) */ INSERT INTO t(a /* c, d) */, b) VALUES (?, now())",
			args:   []any{"a"},
			expect: "/* values (x) */ INSERT INTO t(a /* c, d) */, b) VALUES ('a', now()), ('a', now())",
		},
		{
			name:   "apostrophe in line comment",
			stmt:   "-- user's name\nINSERT INTO t(a, b) VALUES (?, 'x')",
			args:   []any{"a"},
			expect: "-- user's name\nINSERT INTO t(a, b) VALUES ('a', 'x'), ('a', 'x')",
		},
		{
			name:   "empty line comments",
			stmt:   "--\n-- header\n--\nINSERT INTO t(a, b) VALUES (?, ?)",
			args:   []any{"a", 1},
			expect: "--\n-- header\n--\nINSERT INTO t(a, b) VALUES ('a', 1), ('a', 1)",
		},
		{
			name:   "comma in line comment before values",
			stmt:   "INSERT INTO t(a, b) VALUES --a, b\n(?, ?)",
			args:   []any{"a", 1},
			expect: "INSERT INTO t(a, b) VALUES ('a', 1), ('a', 1)",
		},
		{
			name:   "comment marks in quotes",
			stmt:   "INSERT INTO t(a, b, c) VALUES ('/*', ?, '*/')",
			args:   []any{"a"},
			expect: "INSERT INTO t(a, b, c) VALUES ('/*', 'a', '*/'), ('/*', 'a', '*/')",
		},
		{
			name:   "escaped quote and parentheses in quotes",
			stmt:   `INSERT INTO users(name, note) VALUES (?, '\')(')`,
			args:   []any{"a"},
			expect: `INSERT INTO users(name, note) VALUES ('a', '\')('), ('a', '\')(')`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var conn mockedConn
			inserter, err := NewBulkInserter(&conn, test.stmt)
			if !assert.NoError(t, err) {
				return
			}

			assert.NoError(t, inserter.Insert(test.args...))
			assert.NoError(t, inserter.Insert(test.args...))
			inserter.Flush()
			assert.Equal(t, test.expect, conn.query)
		})
	}
}

func TestBulkInserter_Update(t *testing.T) {
	conn := mockedConn{
		execErr: errors.New("foo"),
	}
	_, err := NewBulkInserter(&conn, `INSERT INTO classroom_dau(classroom, user, count) VALUES()`)
	assert.NotNil(t, err)
	_, err = NewBulkInserter(&conn, `INSERT INTO classroom_dau(classroom, user, count) VALUES(?)`)
	assert.NotNil(t, err)
	inserter, err := NewBulkInserter(&conn, `INSERT INTO classroom_dau(classroom, user, count) VALUES(?, ?, ?)`)
	assert.Nil(t, err)
	inserter.inserter.Execute([]string{"bar"})
	inserter.SetResultHandler(func(result sql.Result, err error) {
	})
	inserter.UpdateOrDelete(func() {})
	inserter.inserter.Execute([]string(nil))
	assert.NotNil(t, inserter.UpdateStmt("foo"))
	assert.NotNil(t, inserter.Insert("foo", "bar"))
}

func TestBulkInserter_UpdateStmt(t *testing.T) {
	var updated int32
	conn := mockedConn{
		execErr: errors.New("foo"),
		updateCallback: func(query string, args []any) {
			count := atomic.AddInt32(&updated, 1)
			assert.Empty(t, args)
			assert.Equal(t, 100, strings.Count(query, "foo"))
			if count == 1 {
				assert.Equal(t, 0, strings.Count(query, "bar"))
			} else {
				assert.Equal(t, 100, strings.Count(query, "bar"))
			}
		},
	}

	inserter, err := NewBulkInserter(&conn, `INSERT INTO classroom_dau(classroom) VALUES(?)`)
	assert.NoError(t, err)

	var wg1 sync.WaitGroup
	wg1.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg1.Done()
			for i := 0; i < 50; i++ {
				assert.NoError(t, inserter.Insert("foo"))
			}
		}()
	}
	wg1.Wait()

	assert.NoError(t, inserter.UpdateStmt(`INSERT INTO classroom_dau(classroom, user) VALUES(?, ?)`))

	var wg2 sync.WaitGroup
	wg2.Add(1)
	go func() {
		defer wg2.Done()
		for i := 0; i < 100; i++ {
			assert.NoError(t, inserter.Insert("foo", "bar"))
		}
		inserter.Flush()
	}()
	wg2.Wait()

	assert.Equal(t, int32(2), atomic.LoadInt32(&updated))
}
