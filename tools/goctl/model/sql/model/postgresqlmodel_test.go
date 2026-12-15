package model

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// expressionIndexConn 只覆盖 FindIndex 的元数据查询，模拟 sys_dept 上的三个索引：
// 主键、public_id 唯一约束、(parent_id, lower(dept_name)) 部分唯一索引。
// 表达式键在 pg_attribute 中记为占位列名 "lower"。
type expressionIndexConn struct {
	sqlx.SqlConn
}

func (c expressionIndexConn) QueryRowsPartial(v any, _ string, _ ...any) error {
	rows := []*PostgreIndex{
		{IndexName: ns("sys_dept_pkey"), IsUnique: nb(true), IsPrimary: nb(true), ColumnName: ns("id"), IndexSort: ni(1)},
		{IndexName: ns("uq_sys_dept_public_id"), IsUnique: nb(true), ColumnName: ns("public_id"), IndexSort: ni(1)},
		{IndexName: ns("uq_sys_dept_sibling_name_active"), IsUnique: nb(true), ColumnName: ns("parent_id"), IndexSort: ni(1),
			Predicate: ns("(deleted_at IS NULL)"), HasExpr: nb(true)},
		{IndexName: ns("uq_sys_dept_sibling_name_active"), IsUnique: nb(true), ColumnName: ns("lower"), IndexSort: ni(2),
			Predicate: ns("(deleted_at IS NULL)"), HasExpr: nb(true)},
	}
	*(v.(*[]*PostgreIndex)) = rows
	return nil
}

func ns(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
func nb(b bool) sql.NullBool     { return sql.NullBool{Bool: b, Valid: true} }
func ni(i int32) sql.NullInt32   { return sql.NullInt32{Int32: i, Valid: true} }

func TestGetIndexSkipsExpressionIndexes(t *testing.T) {
	m := NewPostgreSqlModel(expressionIndexConn{})
	index, err := m.getIndex("public", "sys_dept")
	assert.NoError(t, err)

	// 主键与 public_id 唯一约束保留。
	assert.Len(t, index["id"], 1)
	assert.Equal(t, indexPri, index["id"][0].IndexName)
	assert.Len(t, index["public_id"], 1)
	assert.Equal(t, "uq_sys_dept_public_id", index["public_id"][0].IndexName)

	// 表达式索引整条跳过：parent_id 不得被当成唯一键，占位列 lower 也不得出现。
	_, hasParent := index["parent_id"]
	assert.False(t, hasParent, "parent_id 单列不是唯一键，不能生成 FindOneByParentId")
	_, hasPlaceholder := index["lower"]
	assert.False(t, hasPlaceholder)
}

func TestGetIndexKeepsPlainPartialIndexes(t *testing.T) {
	// 不含表达式键的部分唯一索引（如 sys_menu 的 (parent_id, name) WHERE deleted_at IS NULL）
	// 必须照常保留，HasExpr 为 NULL/False 时不过滤。
	m := NewPostgreSqlModel(plainPartialIndexConn{})
	index, err := m.getIndex("public", "sys_menu")
	assert.NoError(t, err)
	assert.Len(t, index["parent_id"], 1)
	assert.Equal(t, "uq_sys_menu_sibling_name_active", index["parent_id"][0].IndexName)
	assert.Equal(t, "(deleted_at IS NULL)", index["parent_id"][0].Predicate)
	assert.Len(t, index["name"], 1)
}

type plainPartialIndexConn struct {
	sqlx.SqlConn
}

func (plainPartialIndexConn) QueryRowsPartial(v any, _ string, _ ...any) error {
	*(v.(*[]*PostgreIndex)) = []*PostgreIndex{
		{IndexName: ns("uq_sys_menu_sibling_name_active"), IsUnique: nb(true), ColumnName: ns("parent_id"), IndexSort: ni(1),
			Predicate: ns("(deleted_at IS NULL)")},
		{IndexName: ns("uq_sys_menu_sibling_name_active"), IsUnique: nb(true), ColumnName: ns("name"), IndexSort: ni(2),
			Predicate: ns("(deleted_at IS NULL)")},
	}
	return nil
}
