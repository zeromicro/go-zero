package builder

import (
	"database/sql"
	"database/sql/driver"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type mockedUser struct {
	ID       string `db:"id" json:"id,omitempty"`
	UserName string `db:"user_name" json:"userName,omitempty"`
	Sex      int    `db:"sex" json:"sex,omitempty"`
	UUID     string `db:"uuid" uuid:"uuid,omitempty"`
	Age      int    `db:"age" json:"age"`
}

func TestFieldNames(t *testing.T) {
	t.Run("new", func(t *testing.T) {
		var u mockedUser
		out := RawFieldNames(&u)
		expected := []string{"`id`", "`user_name`", "`sex`", "`uuid`", "`age`"}
		assert.Equal(t, expected, out)
	})
}

type mockedUserWithOptions struct {
	ID       string `db:"id" json:"id,omitempty"`
	UserName string `db:"user_name,type=varchar,length=255" json:"userName,omitempty"`
	Sex      int    `db:"sex" json:"sex,omitempty"`
	UUID     string `db:",type=varchar,length=16" uuid:"uuid,omitempty"`
	Age      int    `db:"age" json:"age"`
}

func TestFieldNamesWithTagOptions(t *testing.T) {
	t.Run("new", func(t *testing.T) {
		var u mockedUserWithOptions
		out := RawFieldNames(&u)
		expected := []string{"`id`", "`user_name`", "`sex`", "`UUID`", "`age`"}
		assert.Equal(t, expected, out)
	})
}

type mockedUserWithDashTag struct {
	ID       string `db:"id" json:"id,omitempty"`
	UserName string `db:"user_name" json:"userName,omitempty"`
	Mobile   string `db:"-" json:"mobile,omitempty"`
}

func TestFieldNamesWithDashTag(t *testing.T) {
	t.Run("new", func(t *testing.T) {
		var u mockedUserWithDashTag
		out := RawFieldNames(&u)
		expected := []string{"`id`", "`user_name`"}
		assert.Equal(t, expected, out)
	})
}

type mockedUserWithDashTagAndOptions struct {
	ID       string `db:"id" json:"id,omitempty"`
	UserName string `db:"user_name,type=varchar,length=255" json:"userName,omitempty"`
	Mobile   string `db:"-,type=varchar,length=255" json:"mobile,omitempty"`
}

func TestFieldNamesWithDashTagAndOptions(t *testing.T) {
	t.Run("new", func(t *testing.T) {
		var u mockedUserWithDashTagAndOptions
		out := RawFieldNames(&u)
		expected := []string{"`id`", "`user_name`"}
		assert.Equal(t, expected, out)
	})
}

func TestPostgreSqlJoin(t *testing.T) {
	// Test with empty input array
	var input []string
	var expectedOutput string
	assert.Equal(t, expectedOutput, PostgreSqlJoin(input))

	// Test with single element input array
	input = []string{"foo"}
	expectedOutput = "foo = $2"
	assert.Equal(t, expectedOutput, PostgreSqlJoin(input))

	// Test with multiple elements input array
	input = []string{"foo", "bar", "baz"}
	expectedOutput = "foo = $2, bar = $3, baz = $4"
	assert.Equal(t, expectedOutput, PostgreSqlJoin(input))
}

type testStruct struct {
	Foo string `db:"foo"`
	Bar int    `db:"bar"`
	Baz bool   `db:"-"`
}

func TestRawFieldNames(t *testing.T) {
	// Test with a struct without tags
	in := struct {
		Foo string
		Bar int
	}{}
	expectedOutput := []string{"`Foo`", "`Bar`"}
	assert.ElementsMatch(t, expectedOutput, RawFieldNames(in))

	// Test pg without db tag
	expectedOutput = []string{"Foo", "Bar"}
	assert.ElementsMatch(t, expectedOutput, RawFieldNames(in, true))

	// Test with a struct with tags
	input := testStruct{}
	expectedOutput = []string{"`foo`", "`bar`"}
	assert.ElementsMatch(t, expectedOutput, RawFieldNames(input))

	// Test with nil input (pointer)
	var nilInput *testStruct
	assert.Panics(t, func() {
		RawFieldNames(nilInput)
	}, "RawFieldNames should panic with nil input")

	// Test with non-struct input
	inputInt := 42
	assert.Panics(t, func() {
		RawFieldNames(inputInt)
	}, "RawFieldNames should panic with non-struct input")

	// Test with PostgreSQL flag
	input = testStruct{}
	expectedOutput = []string{"foo", "bar"}
	assert.ElementsMatch(t, expectedOutput, RawFieldNames(input, true))
}

type cycleNode struct {
	*cycleNode
	ID int64 `db:"id"`
}

type cycleA struct {
	*cycleB
	A int64 `db:"a"`
}

type cycleB struct {
	*cycleA
	B int64 `db:"b"`
}

func TestRawFieldNamesEmbeddedAndUnexported(t *testing.T) {
	type BaseModel struct {
		ID        int64 `db:"id"`
		CreatedAt int64 `db:"created_at"`
		secret    string
	}
	type AuditModel struct {
		UpdatedBy string `db:"updated_by"`
		Deleted   bool   `db:"-"`
	}
	type DeepLeaf struct {
		Leaf string `db:"leaf"`
	}
	type DeepMid struct {
		*DeepLeaf
		Mid string `db:"mid"`
	}
	type unexportedBase struct {
		ID     int64 `db:"id"`
		hidden string
	}
	type SoftDeleteModel struct {
		ID           int64 `db:"id"`
		sql.NullTime `db:"deleted_at"`
	}
	type softDeleteUnexported struct {
		ID           int64 `db:"id"`
		sql.NullTime `db:"deleted_at"`
	}
	type ExportedInt int
	type unexportedInt int

	tests := []struct {
		name string
		in   any
		pg   bool
		want []string
	}{
		{
			name: "value embedded struct",
			in: &struct {
				BaseModel
				Name string `db:"name"`
			}{},
			want: []string{"`id`", "`created_at`", "`name`"},
		},
		{
			name: "value embedded struct postgres",
			in: &struct {
				BaseModel
				Name string `db:"name"`
			}{},
			pg:   true,
			want: []string{"id", "created_at", "name"},
		},
		{
			name: "nil pointer embedded struct",
			in: &struct {
				*BaseModel
				Name string `db:"name"`
			}{},
			want: []string{"`id`", "`created_at`", "`name`"},
		},
		{
			name: "nil pointer embedded struct postgres",
			in: &struct {
				*BaseModel
				Name string `db:"name"`
			}{},
			pg:   true,
			want: []string{"id", "created_at", "name"},
		},
		{
			name: "non-nil pointer embedded struct",
			in: &struct {
				*BaseModel
				Name string `db:"name"`
			}{BaseModel: &BaseModel{secret: "private"}},
			want: []string{"`id`", "`created_at`", "`name`"},
		},
		{
			name: "multi-level nested value and nil pointer embeddings",
			in: &struct {
				DeepMid
				*AuditModel
				Name string `db:"name"`
			}{},
			want: []string{"`leaf`", "`mid`", "`updated_by`", "`name`"},
		},
		{
			name: "embedded struct ignored with dash tag",
			in: &struct {
				BaseModel `db:"-"`
				Name      string `db:"name"`
			}{},
			want: []string{"`name`"},
		},
		{
			name: "pointer embedded struct ignored with dash tag and options",
			in: &struct {
				*BaseModel `db:"-,type=ignored"`
				Name       string `db:"name"`
			}{},
			want: []string{"`name`"},
		},
		{
			name: "embedded struct with explicit db tag kept as single column",
			in: &struct {
				BaseModel `db:"base_info"`
				Name      string `db:"name"`
			}{},
			want: []string{"`base_info`", "`name`"},
		},
		{
			name: "unexported fields skipped regardless of tag",
			in: &struct {
				ID       int64 `db:"id"`
				secret   string
				internal int `db:"internal"`
				Name     string
			}{},
			want: []string{"`id`", "`Name`"},
		},
		{
			name: "unexported embedded struct value expands exported fields",
			in: &struct {
				unexportedBase
				Name string `db:"name"`
			}{unexportedBase: unexportedBase{hidden: "private"}},
			want: []string{"`id`", "`name`"},
		},
		{
			name: "unexported embedded struct pointer expands exported fields",
			in: &struct {
				*unexportedBase
				Name string `db:"name"`
			}{},
			want: []string{"`id`", "`name`"},
		},
		{
			name: "unexported embedded struct with explicit db tag skipped",
			in: &struct {
				unexportedBase `db:"base"`
				Name           string `db:"name"`
			}{},
			want: []string{"`name`"},
		},
		{
			name: "composite embedded struct containing tagged embedded sql.NullTime expands",
			in: &struct {
				SoftDeleteModel
				Name string `db:"name"`
			}{},
			want: []string{"`id`", "`deleted_at`", "`name`"},
		},
		{
			name: "unexported composite embedded struct containing tagged embedded sql.NullTime expands",
			in: &struct {
				softDeleteUnexported
				Name string `db:"name"`
			}{},
			want: []string{"`id`", "`deleted_at`", "`name`"},
		},
		{
			name: "embedded sql.NullString and time.Time with explicit or dash tags",
			in: &struct {
				sql.NullString `db:"nickname"`
				time.Time      `db:"created_at"`
				*sql.NullInt64 `db:"-"`
				Name           string `db:"name"`
			}{},
			want: []string{"`nickname`", "`created_at`", "`name`"},
		},
		{
			name: "embedded mutex with only unexported fields emits no column",
			in: &struct {
				sync.Mutex
				ID int64 `db:"id"`
			}{},
			want: []string{"`id`"},
		},
		{
			name: "non-struct anonymous fields respect export visibility",
			in: &struct {
				ExportedInt
				unexportedInt
				Name string `db:"name"`
			}{},
			want: []string{"`ExportedInt`", "`name`"},
		},
		{
			name: "self-referential embedded pointer terminates",
			in:   &cycleNode{cycleNode: &cycleNode{}},
			want: []string{"`id`"},
		},
		{
			name: "mutually recursive embedded pointers terminate",
			in:   &cycleA{},
			want: []string{"`b`", "`a`"},
		},
		{
			name: "whitespace trimmed in db tags without comma",
			in: &struct {
				ID   int64 `db:" id "`
				Skip int64 `db:" - "`
			}{},
			want: []string{"`id`"},
		},
		{
			name: "only unexported fields returns empty non-nil slice",
			in: &struct {
				a int
				b string `db:"b"`
			}{},
			want: []string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			if tc.pg {
				got = RawFieldNames(tc.in, true)
			} else {
				got = RawFieldNames(tc.in)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

type ScanOnly struct{ Data string }

func (*ScanOnly) Scan(any) error { return nil }

type ValueOnly struct{ Data string }

func (v ValueOnly) Value() (driver.Value, error) { return v.Data, nil }

func TestRawFieldNamesEmbeddedScalars(t *testing.T) {
	type CreatedAt = time.Time
	type Nickname = sql.NullString
	type Row struct {
		ID int
		CreatedAt
		Nickname
		ScanOnly
		ValueOnly
	}
	type Pointers struct {
		*CreatedAt
		*Nickname
		*ScanOnly
		*ValueOnly
	}
	type Model struct {
		ID int `db:"ID"`
		sql.NullString
	}

	assert.Equal(t, []string{"`ID`", "`CreatedAt`", "`Nickname`", "`ScanOnly`", "`ValueOnly`"},
		RawFieldNames(Row{}))
	assert.Equal(t, []string{"CreatedAt", "Nickname", "ScanOnly", "ValueOnly"},
		RawFieldNames(&Pointers{}, true))
	assert.Equal(t, []string{"ID", "NullString"}, RawFieldNames(struct{ Model }{}, true))
}

func TestRawFieldNamesEmbeddedScalarWrapper(t *testing.T) {
	type Nickname struct{ sql.NullString }
	type Tagged struct {
		*sql.NullString `db:"nickname"`
	}

	assert.Equal(t, []string{"Nickname"}, RawFieldNames(struct{ Nickname }{}, true))
	assert.Equal(t, []string{"nickname"}, RawFieldNames(struct{ Tagged }{}, true))
}

type Code struct {
	sql.NullString
	Prefix string
}

func (c Code) Value() (driver.Value, error) { return c.Prefix + c.String, nil }
func (c *Code) Scan(v any) error            { return c.NullString.Scan(v) }

func TestRawFieldNamesPromotedMethods(t *testing.T) {
	type Model struct {
		ID             int `db:"id"`
		sql.NullString `db:"nickname"`
	}
	type Wrapper struct{ *Model }
	type Row struct {
		Wrapper
		Code
	}
	assert.Equal(t, []string{"id", "nickname", "Code"}, RawFieldNames(Row{}, true))
}

// Without named db columns an embedded Scanner or Valuer is a single
// column, even if the methods are promoted or a child is ignored.
func TestRawFieldNamesUntaggedScalarModel(t *testing.T) {
	type Model struct {
		ID int
		sql.NullString
	}
	type Recursive struct {
		*Recursive
		sql.NullString
		Metadata string `db:"-"`
	}
	assert.Equal(t, []string{"Model"}, RawFieldNames(struct{ Model }{}, true))
	assert.Equal(t, []string{"Recursive"}, RawFieldNames(struct{ Recursive }{}, true))
}
