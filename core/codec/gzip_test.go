package codec

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGzip(t *testing.T) {
	var buf bytes.Buffer
	for i := 0; i < 10000; i++ {
		fmt.Fprint(&buf, i)
	}

	bs := Gzip(buf.Bytes())
	actual, err := Gunzip(bs)

	assert.Nil(t, err)
	assert.True(t, len(bs) < buf.Len())
	assert.Equal(t, buf.Bytes(), actual)
}

func TestGunzip(t *testing.T) {
	tests := []struct {
		name        string
		input       []byte
		expected    []byte
		expectedErr error
	}{
		{
			name: "valid input",
			input: func() []byte {
				var buf bytes.Buffer
				gz := gzip.NewWriter(&buf)
				gz.Write([]byte("hello"))
				gz.Close()
				return buf.Bytes()
			}(),
			expected:    []byte("hello"),
			expectedErr: nil,
		},
		{
			name:        "invalid input",
			input:       []byte("invalid input"),
			expected:    nil,
			expectedErr: gzip.ErrHeader,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Gunzip(test.input)

			if !bytes.Equal(result, test.expected) {
				t.Errorf("unexpected result: %v", result)
			}

			if !errors.Is(err, test.expectedErr) {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestGunzipLimit(t *testing.T) {
	const limit = 1024

	t.Run("exactly the limit", func(t *testing.T) {
		data := bytes.Repeat([]byte("a"), limit)
		actual, err := gunzip(Gzip(data), limit)
		assert.NoError(t, err)
		assert.Equal(t, data, actual)
	})

	t.Run("one byte over the limit", func(t *testing.T) {
		actual, err := gunzip(Gzip(bytes.Repeat([]byte("a"), limit+1)), limit)
		assert.ErrorIs(t, err, errUnzipLimitExceeded)
		assert.Nil(t, actual)
	})
}

func TestGunzipMultipleMembers(t *testing.T) {
	data := append(Gzip([]byte("abc")), Gzip([]byte("def"))...)

	actual, err := gunzip(data, 6)
	assert.NoError(t, err)
	assert.Equal(t, []byte("abcdef"), actual)

	actual, err = gunzip(data, 5)
	assert.ErrorIs(t, err, errUnzipLimitExceeded)
	assert.Nil(t, actual)
}

func TestGunzipInvalidChecksumAtLimit(t *testing.T) {
	data := Gzip([]byte("abc"))
	data[len(data)-8] ^= 1 // corrupt the CRC32 in the gzip trailer

	actual, err := gunzip(data, 3)
	assert.ErrorIs(t, err, gzip.ErrChecksum)
	assert.Nil(t, actual)
}
