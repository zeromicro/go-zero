package proc

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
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
	if runtime.GOOS == "windows" {
		// StartProfile returns a no-op stopper on Windows.
		assert.NotContains(t, c.String(), ".pprof")
	} else {
		assert.Contains(t, c.String(), ".pprof")
	}
}
