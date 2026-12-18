//go:build darwin || linux || freebsd

package proc

import (
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"runtime/trace"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/logx/logtest"
)

func TestTraceProfileClosesFile(t *testing.T) {
	if trace.IsEnabled() {
		t.Skip("test requires control of runtime tracing")
	}
	logtest.Discard(t)
	// A garbage collection could otherwise close a leaked file before we check it.
	defer debug.SetGCPercent(debug.SetGCPercent(-1))

	t.Run("stop", func(t *testing.T) {
		t.Setenv("TMPDIR", t.TempDir())
		var p Profile
		p.startTraceProfile()
		defer p.Stop()
		require.True(t, trace.IsEnabled())
		require.True(t, traceFileOpen(t))

		p.Stop()
		require.False(t, traceFileOpen(t))
	})

	t.Run("start fails", func(t *testing.T) {
		t.Setenv("TMPDIR", t.TempDir())
		require.NoError(t, trace.Start(io.Discard))
		defer trace.Stop()

		var p Profile
		p.startTraceProfile()
		require.Empty(t, p.closers)
		require.True(t, trace.IsEnabled())
		require.False(t, traceFileOpen(t))
	})
}

func traceFileOpen(t *testing.T) bool {
	t.Helper()
	files, err := os.ReadDir(os.TempDir())
	require.NoError(t, err)
	require.Len(t, files, 1)
	var target syscall.Stat_t
	require.NoError(t, syscall.Stat(filepath.Join(os.TempDir(), files[0].Name()), &target))

	// Match only this trace file, ignoring unrelated descriptors opened by the runtime.
	fds, err := os.ReadDir("/dev/fd")
	if os.IsNotExist(err) {
		t.Skip("descriptor directory unavailable")
	}
	require.NoError(t, err)
	for _, entry := range fds {
		fd, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		var st syscall.Stat_t
		if syscall.Fstat(fd, &st) == nil && st.Dev == target.Dev && st.Ino == target.Ino {
			return true
		}
	}
	return false
}
