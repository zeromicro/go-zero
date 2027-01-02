package sqlx

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/zeromicro/go-zero/core/executors"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stringx"
)

const (
	flushInterval = time.Second
	maxBulkRows   = 1000
)

var (
	emptyBulkStmt bulkStmt
	// commentOrQuotedRegex matches comments and quoted strings or names.
	commentOrQuotedRegex = regexp.MustCompile("(?s)/\\*.*?\\*/|--[^\n]*|#[ \t][^\n]*|'(?:\\\\.|[^'\\\\])*'|\"(?:\\\\.|[^\"\\\\])*\"|`(?:\\\\.|[^`\\\\])*`")
	// valuesRegex matches the values keyword up to the opening parenthesis of the values.
	valuesRegex = regexp.MustCompile("(?i)(\\bvalues\\b)[^(),'\"`]*\\(")
)

type (
	// ResultHandler defines the method of result handlers.
	ResultHandler func(sql.Result, error)

	// A BulkInserter is used to batch insert records.
	// Postgresql is not supported yet, because of the sql is formatted with symbol `$`.
	// Oracle is not supported yet, because of the sql is formatted with symbol `:`.
	BulkInserter struct {
		executor *executors.PeriodicalExecutor
		inserter *dbInserter
		stmt     bulkStmt
		lock     sync.RWMutex // guards stmt
	}

	bulkStmt struct {
		prefix      string
		valueFormat string
		suffix      string
	}
)

// NewBulkInserter returns a BulkInserter.
func NewBulkInserter(sqlConn SqlConn, stmt string) (*BulkInserter, error) {
	bkStmt, err := parseInsertStmt(stmt)
	if err != nil {
		return nil, err
	}

	inserter := &dbInserter{
		sqlConn: sqlConn,
		stmt:    bkStmt,
	}

	return &BulkInserter{
		executor: executors.NewPeriodicalExecutor(flushInterval, inserter),
		inserter: inserter,
		stmt:     bkStmt,
	}, nil
}

// Flush flushes all the pending records.
func (bi *BulkInserter) Flush() {
	bi.executor.Flush()
}

// Insert inserts given args.
func (bi *BulkInserter) Insert(args ...any) error {
	bi.lock.RLock()
	defer bi.lock.RUnlock()

	value, err := format(bi.stmt.valueFormat, args...)
	if err != nil {
		return err
	}

	bi.executor.Add(value)

	return nil
}

// SetResultHandler sets the given handler.
func (bi *BulkInserter) SetResultHandler(handler ResultHandler) {
	bi.executor.Sync(func() {
		bi.inserter.resultHandler = handler
	})
}

// UpdateOrDelete runs update or delete queries, which flushes pending records first.
func (bi *BulkInserter) UpdateOrDelete(fn func()) {
	bi.executor.Flush()
	fn()
}

// UpdateStmt updates the insert statement.
func (bi *BulkInserter) UpdateStmt(stmt string) error {
	bkStmt, err := parseInsertStmt(stmt)
	if err != nil {
		return err
	}

	bi.lock.Lock()
	defer bi.lock.Unlock()

	// with write lock, it doesn't matter what's the order of setting bi.stmt and calling flush.
	bi.stmt = bkStmt
	bi.executor.Flush()
	bi.executor.Sync(func() {
		bi.inserter.stmt = bkStmt
	})

	return nil
}

type dbInserter struct {
	sqlConn       SqlConn
	stmt          bulkStmt
	values        []string
	resultHandler ResultHandler
}

func (in *dbInserter) AddTask(task any) bool {
	in.values = append(in.values, task.(string))
	return len(in.values) >= maxBulkRows
}

func (in *dbInserter) Execute(bulk any) {
	values := bulk.([]string)
	if len(values) == 0 {
		return
	}

	stmtWithoutValues := in.stmt.prefix
	valuesStr := strings.Join(values, ", ")
	stmt := strings.Join([]string{stmtWithoutValues, valuesStr}, " ")
	if len(in.stmt.suffix) > 0 {
		stmt = strings.Join([]string{stmt, in.stmt.suffix}, " ")
	}
	result, err := in.sqlConn.Exec(stmt)
	if in.resultHandler != nil {
		in.resultHandler(result, err)
	} else if err != nil {
		logx.Errorf("sql: %s, error: %s", stmt, err)
	}
}

func (in *dbInserter) RemoveAll() any {
	values := in.values
	in.values = nil
	return values
}

func parseInsertStmt(stmt string) (bulkStmt, error) {
	masked := maskCommentsAndQuoted(stmt)
	loc := valuesRegex.FindStringSubmatchIndex(masked)
	if loc == nil || loc[0] == 0 {
		return emptyBulkStmt, fmt.Errorf("bad sql: %q", stmt)
	}

	pos, keywordEnd, left := loc[0], loc[3], loc[1]-1

	var columns int
	right := strings.LastIndexByte(masked[:pos], ')')
	if right > 0 {
		left := strings.LastIndexByte(masked[:right], '(')
		if left > 0 {
			values := masked[left+1 : right]
			values = stringx.Filter(values, func(r rune) bool {
				return r == ' ' || r == '\t' || r == '\r' || r == '\n'
			})
			fields := strings.FieldsFunc(values, func(r rune) bool {
				return r == ','
			})
			columns = len(fields)
		}
	}

	var variables int
	var valueFormat string
	var suffix string
	size, count := scanValues(masked[left:])
	if size > 0 {
		valueFormat = stmt[left : left+size]
		variables = strings.Count(valueFormat, "?")
		suffix = strings.TrimSpace(stmt[left+size:])
	}

	if variables == 0 {
		return emptyBulkStmt, fmt.Errorf("no variables: %q", stmt)
	}
	if columns > 0 && columns != variables && columns != count {
		return emptyBulkStmt, fmt.Errorf("columns and variables mismatch: %q", stmt)
	}

	return bulkStmt{
		prefix:      stmt[:keywordEnd],
		valueFormat: valueFormat,
		suffix:      suffix,
	}, nil
}

// maskCommentsAndQuoted replaces comments with spaces and quoted parts with quotes,
// so that their content is not parsed. The positions in the statement stay the same.
func maskCommentsAndQuoted(stmt string) string {
	return commentOrQuotedRegex.ReplaceAllStringFunc(stmt, func(s string) string {
		if s[0] == '/' || s[0] == '-' || s[0] == '#' {
			return strings.Repeat(" ", len(s))
		}
		return strings.Repeat("'", len(s))
	})
}

// scanValues returns the size of the parenthesized values that s starts with,
// and the number of values in it. The size is 0 if the parentheses are not closed.
func scanValues(s string) (size, count int) {
	var depth int
	count = 1

	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1, count
			}
		case ',':
			if depth == 1 {
				count++
			}
		}
	}

	return 0, 0
}
