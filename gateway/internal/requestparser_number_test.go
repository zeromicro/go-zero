package internal

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestNewRequestParserPreservesLargeIntegers(t *testing.T) {
	const body = `{"uninterpretedOption":[{"positiveIntValue":9007199254740993}]}`
	for _, target := range []string{"/", "/?extra=x"} {
		t.Run(target, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			parser, err := NewRequestParser(r, nil)
			require.NoError(t, err)

			var opts descriptorpb.FileOptions
			require.NoError(t, parser.Next(&opts))
			require.Len(t, opts.UninterpretedOption, 1)
			assert.Equal(t, uint64(9007199254740993), opts.UninterpretedOption[0].GetPositiveIntValue())
		})
	}
}
