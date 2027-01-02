package sqlfield

import (
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestExpand(t *testing.T) {
	type Model struct {
		ID int `db:" id ,primary"`
		sql.NullString
	}
	type Wrapper struct{ *Model }
	type Recursive struct {
		*Recursive
		sql.NullString
		Metadata string `db:"-"`
	}
	type Plain struct{ Count int }
	type Row struct {
		Plain
		Wrapper
		Recursive
		sql.NullInt64
		time.Time
		Model `db:"payload"`
		Named Model
	}
	require.Equal(t, "id", Tag(reflect.TypeFor[Model]().Field(0)))
	row := reflect.TypeFor[Row]()
	for i, want := range []bool{true, true, false, false, false, false, false} {
		field := row.Field(i)
		require.Equal(t, want, Expand(field, field.Type, Tag(field)), field.Name)
	}
}
