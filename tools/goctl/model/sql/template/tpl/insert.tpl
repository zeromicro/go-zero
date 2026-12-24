func (m *default{{.upperStartCamelObject}}Model) Insert(ctx context.Context, data *{{.upperStartCamelObject}}) (sql.Result,error) {
	{{if .withCache}}{{.keys}}
    ret, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (result sql.Result, err error) {
		query := {{if .defaultValues}}fmt.Sprintf("insert into %s default values", m.table){{else}}fmt.Sprintf("insert into %s (%s) values ({{.expression}})", m.table, {{.lowerStartCamelObject}}RowsExpectAutoSet){{end}}
		return conn.ExecCtx(ctx, query{{if not .defaultValues}}, {{.expressionValues}}{{end}})
	}, {{.keyValues}}){{else}}query := {{if .defaultValues}}fmt.Sprintf("insert into %s default values", m.table){{else}}fmt.Sprintf("insert into %s (%s) values ({{.expression}})", m.table, {{.lowerStartCamelObject}}RowsExpectAutoSet){{end}}
    ret,err:=m.conn.ExecCtx(ctx, query{{if not .defaultValues}}, {{.expressionValues}}{{end}}){{end}}
	return ret,err
}
