package gen

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/tools/goctl/model/sql/parser"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
	"github.com/zeromicro/go-zero/tools/goctl/util/stringx"
)

func TestGenInsert_EmptyColumns(t *testing.T) {
	const (
		defaultValues = `query := fmt.Sprintf("insert into %s default values", m.table)`
		emptyValues   = `query := fmt.Sprintf("insert into %s (%s) values ()", m.table, ticketsRowsExpectAutoSet)`
		nameValues    = `query := fmt.Sprintf("insert into %s (%s) values ($1)", m.table, ticketsRowsExpectAutoSet)`
	)

	// use the builtin templates, not the ones in the user's goctl home
	pathx.RegisterGoctlHome(t.TempDir())
	t.Cleanup(func() { pathx.RegisterGoctlHome("") })

	id := &parser.Field{Name: stringx.From("id"), DataType: "int64"}
	name := &parser.Field{Name: stringx.From("name"), DataType: "string"}

	tests := []struct {
		name          string
		fields        []*parser.Field
		ignoreColumns []string
		withCache     bool
		postgreSql    bool
		query         string
		exec          string
	}{
		{
			name:       "postgres with primary key only",
			fields:     []*parser.Field{id},
			postgreSql: true,
			query:      defaultValues,
			exec:       "m.conn.ExecCtx(ctx, query)",
		},
		{
			name:       "postgres with primary key only and cache",
			fields:     []*parser.Field{id},
			withCache:  true,
			postgreSql: true,
			query:      defaultValues,
			exec:       "return conn.ExecCtx(ctx, query)",
		},
		{
			name:          "postgres with other columns ignored",
			fields:        []*parser.Field{id, name},
			ignoreColumns: []string{"name"},
			postgreSql:    true,
			query:         defaultValues,
			exec:          "m.conn.ExecCtx(ctx, query)",
		},
		{
			name:       "postgres with columns",
			fields:     []*parser.Field{id, name},
			postgreSql: true,
			query:      nameValues,
			exec:       "m.conn.ExecCtx(ctx, query, data.Name)",
		},
		{
			name:   "mysql with primary key only",
			fields: []*parser.Field{id},
			query:  emptyValues,
			exec:   "m.conn.ExecCtx(ctx, query, )",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := Table{
				Table: parser.Table{
					Name:       stringx.From("tickets"),
					PrimaryKey: parser.Primary{Field: *id, AutoIncrement: true},
					Fields:     tt.fields,
				},
				ignoreColumns: tt.ignoreColumns,
			}

			code, _, err := genInsert(table, tt.withCache, tt.postgreSql)
			assert.NoError(t, err)
			assert.Contains(t, code, tt.query)
			assert.Contains(t, code, tt.exec)
		})
	}
}
