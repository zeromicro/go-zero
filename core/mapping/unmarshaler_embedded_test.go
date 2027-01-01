package mapping

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type embeddedLower struct {
	Name string `json:"name,optional"`
}

type EmbeddedExported struct {
	Name string `json:"name,optional"`
}

const embeddedPointerErrPrefix = "cannot set embedded pointer to unexported struct"

func TestUnmarshalEmbeddedPointerToUnexportedStruct(t *testing.T) {
	var v struct {
		*embeddedLower
		Other string `json:"other,optional"`
	}

	err := UnmarshalJsonMap(map[string]any{"name": "foo", "other": "bar"}, &v)
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrUnexportedEmbeddedPointer)
	assert.Contains(t, err.Error(), embeddedPointerErrPrefix)
}

func TestUnmarshalEmbeddedPointerToUnexportedStructPreallocated(t *testing.T) {
	v := struct {
		*embeddedLower
		Other string `json:"other,optional"`
	}{
		embeddedLower: &embeddedLower{},
	}

	err := UnmarshalJsonMap(map[string]any{"name": "foo", "other": "bar"}, &v)
	assert.NoError(t, err)
	assert.Equal(t, "foo", v.Name)
	assert.Equal(t, "bar", v.Other)
}

func TestUnmarshalEmbeddedPointerToExportedStruct(t *testing.T) {
	var v struct {
		*EmbeddedExported
		Other string `json:"other,optional"`
	}

	err := UnmarshalJsonMap(map[string]any{"name": "foo", "other": "bar"}, &v)
	assert.NoError(t, err)
	assert.NotNil(t, v.EmbeddedExported)
	assert.Equal(t, "foo", v.Name)
	assert.Equal(t, "bar", v.Other)
}
