package model

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func TestPostgreSqlModel_FindColumns_AutoIncrement(t *testing.T) {
	tests := []struct {
		name              string
		columnDefault     any
		identityIncrement any
		expected          string
	}{
		{
			name:          "serial",
			columnDefault: "nextval('users_id_seq'::regclass)",
			expected:      "auto_increment",
		},
		{
			name:          "custom sequence name",
			columnDefault: "nextval('custom_id'::regclass)",
			expected:      "auto_increment",
		},
		{
			name:          "sequence of a renamed table",
			columnDefault: "nextval('accounts_id_seq'::regclass)",
			expected:      "auto_increment",
		},
		{
			name:          "sequence in another schema",
			columnDefault: "nextval('other.custom_id'::regclass)",
			expected:      "auto_increment",
		},
		{
			name:          "schema-qualified nextval",
			columnDefault: "pg_catalog.nextval('custom_id'::regclass)",
			expected:      "auto_increment",
		},
		{
			name:          "nextval in an expression",
			columnDefault: "(1000 + nextval('custom_id'::regclass))",
			expected:      "auto_increment",
		},
		{
			name:          "function name ending with nextval",
			columnDefault: "my_nextval()",
		},
		{
			name:          "nextval function in another schema",
			columnDefault: "other.nextval()",
		},
		{
			name:              "identity",
			identityIncrement: 1,
			expected:          "auto_increment",
		},
		{
			name:          "constant default",
			columnDefault: "0",
		},
		{
			name:          "function default",
			columnDefault: "gen_random_uuid()",
		},
		{
			name: "no default",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			assert.NoError(t, err)
			defer db.Close()

			mock.ExpectQuery("select t.num,t.field").
				WithArgs("users", "public").
				WillReturnRows(sqlmock.NewRows([]string{
					"num", "field", "type", "not_null", "comment", "column_default", "identity_increment",
				}).AddRow(1, "id", "int8", true, nil, tt.columnDefault, tt.identityIncrement))
			mock.ExpectQuery("select A.INDEXNAME AS index_name").
				WithArgs("public", "users").
				WillReturnRows(sqlmock.NewRows([]string{
					"index_name", "index_id", "is_unique", "is_primary", "column_name", "index_sort",
				}).AddRow("users_pkey", 1, true, true, "id", 1))

			m := NewPostgreSqlModel(sqlx.NewSqlConnFromDB(db))
			data, err := m.FindColumns("public", "users")
			assert.NoError(t, err)
			if assert.Len(t, data.Columns, 1) {
				assert.Equal(t, tt.expected, data.Columns[0].Extra)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
