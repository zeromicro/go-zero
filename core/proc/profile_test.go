package proc

import (
	"path/filepath"
	"runtime/trace"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/logx/logtest"
)

func TestProfile(t *testing.T) {
	c := logtest.NewCollector(t)
	profiler := StartProfile()
	// start again should not work
	assert.NotNil(t, StartProfile())
	profiler.Stop()
	// stop twice
	profiler.Stop()
	assert.True(t, strings.Contains(c.String(), ".pprof"))
}

func TestProfileSnapshotsFlightRecorder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	r, err := StartFlightRecorder(trace.FlightRecorderConfig{})
	require.NoError(t, err)
	defer r.Stop()

	StartProfile().Stop()
	files, err := filepath.Glob(filepath.Join(dir, "*-flight-*.trace"))
	require.NoError(t, err)
	require.Len(t, files, 1)
}
