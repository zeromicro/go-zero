package env

import (
	"errors"
	"io"
	"os"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestPrepare(t *testing.T) {
	original := bins
	t.Cleanup(func() { bins = original })

	t.Run("all present", func(t *testing.T) {
		bins = []bin{{name: "present", exists: true}}
		require.NoError(t, Prepare(false, false, true))
	})
	t.Run("missing", func(t *testing.T) {
		bins = []bin{{name: "first"}, {name: "present", exists: true}, {name: "last"}}
		cmd := &cobra.Command{}
		err := check(cmd, nil)
		require.True(t, cmd.SilenceUsage)
		require.ErrorContains(t, err, "first, last")
		require.ErrorContains(t, err, "goctl env check --install")
	})
	t.Run("failed install followed by success", func(t *testing.T) {
		failure := errors.New("download failed")
		var installed bool
		bins = []bin{
			{name: "first", get: func(string) (string, error) { return "", failure }},
			{name: "last", get: func(string) (string, error) {
				installed = true
				return "last", nil
			}},
		}
		err := Prepare(true, true, false)
		require.ErrorIs(t, err, failure)
		require.ErrorContains(t, err, "first")
		require.True(t, installed)
	})
	t.Run("installer panic", func(t *testing.T) {
		bins = []bin{{name: "tool", get: func(string) (string, error) { panic("failed") }}}
		require.ErrorContains(t, Prepare(true, true, false), "failed")
	})
	for _, tc := range []struct {
		name, input string
	}{
		{"accepted", "invalid\ny\n"},
		{"declined", "n\n"},
		{"EOF", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, w, err := os.Pipe()
			require.NoError(t, err)
			defer r.Close()
			_, err = w.WriteString(tc.input)
			require.NoError(t, err)
			require.NoError(t, w.Close())
			stdin := os.Stdin
			os.Stdin = r
			defer func() { os.Stdin = stdin }()
			var installed bool
			bins = []bin{{name: "tool", get: func(string) (string, error) {
				installed = true
				return "tool", nil
			}}}
			err = Prepare(true, false, false)
			require.Equal(t, tc.name == "accepted", installed)
			switch tc.name {
			case "accepted":
				require.NoError(t, err)
			case "declined":
				require.ErrorContains(t, err, "missing dependencies: tool")
			case "EOF":
				require.ErrorIs(t, err, io.EOF)
			}
		})
	}
}
