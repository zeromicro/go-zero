package output

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckPathStatError(t *testing.T) {
	// An invalid path must not be treated as a missing file.
	require.Error(t, CheckPath("invalid\x00.go"))
}

func TestCheckPath(t *testing.T) {
	dir := t.TempDir()
	require.ErrorContains(t, CheckPath(dir), "directory")

	path := filepath.Join(dir, "model.go")
	require.NoError(t, CheckPath(path))
	require.NoError(t, os.WriteFile(path, nil, 0644))
	require.NoError(t, CheckPath(path))
}
