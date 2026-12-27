package logx

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/timex"
)

func TestLimitedExecutor_logOrDiscard(t *testing.T) {
	tests := []struct {
		name      string
		threshold time.Duration
		lastTime  time.Duration
		discarded uint32
		executed  bool
	}{
		{
			name:     "zero threshold",
			executed: true,
		},
		{
			name:      "negative threshold",
			threshold: -time.Second,
			executed:  true,
		},
		{
			name:      "first call",
			threshold: time.Duration(1<<63 - 1),
			executed:  true,
		},
		{
			name:      "regular",
			threshold: time.Hour,
			lastTime:  timex.Now(),
			discarded: 10,
			executed:  false,
		},
		{
			name:      "slow",
			threshold: time.Duration(1),
			lastTime:  -1000,
			discarded: 10,
			executed:  true,
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			executor := newLimitedExecutor(0)
			executor.threshold = test.threshold
			executor.discarded = test.discarded
			executor.lastTime.Set(test.lastTime)

			var run int32
			executor.logOrDiscard(func() {
				atomic.AddInt32(&run, 1)
			})
			if test.executed {
				assert.Equal(t, int32(1), atomic.LoadInt32(&run))
				assert.Zero(t, executor.discarded)
			} else {
				assert.Equal(t, int32(0), atomic.LoadInt32(&run))
				assert.Equal(t, test.discarded+1, atomic.LoadUint32(&executor.discarded))
			}
		})
	}
}

func TestLimitedExecutorNil(t *testing.T) {
	var executor *limitedExecutor
	var calls int
	executor.logOrDiscard(func() { calls++ })
	assert.Equal(t, 1, calls)
}

func TestLimitedExecutorConcurrent(t *testing.T) {
	executor := newLimitedExecutor(int(time.Hour.Milliseconds()))
	start := make(chan struct{})
	var calls atomic.Int32
	var wg sync.WaitGroup
	for range 64 {
		wg.Go(func() {
			<-start
			executor.logOrDiscard(func() { calls.Add(1) })
		})
	}
	close(start)
	wg.Wait()
	assert.Equal(t, int32(1), calls.Load())

	// Concurrent discards may already have been reported by the winning call.
	before := executor.discarded
	for range 3 {
		executor.logOrDiscard(func() { calls.Add(1) })
	}
	assert.Equal(t, int32(1), calls.Load())
	assert.Equal(t, before+3, executor.discarded)
}
