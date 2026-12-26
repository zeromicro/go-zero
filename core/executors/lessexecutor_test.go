package executors

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/timex"
)

func TestLessExecutor_DoOrDiscard(t *testing.T) {
	executor := NewLessExecutor(time.Minute)
	assert.True(t, executor.DoOrDiscard(func() {}))
	assert.False(t, executor.DoOrDiscard(func() {}))
	executor.lastTime.Set(timex.Now() - time.Minute - time.Second*30)
	assert.True(t, executor.DoOrDiscard(func() {}))
	assert.False(t, executor.DoOrDiscard(func() {}))
}

func TestLessExecutor_ConcurrentDoOrDiscard(t *testing.T) {
	const callers = 16
	for range 1000 {
		executor := NewLessExecutor(time.Minute)
		start := make(chan struct{})
		var ready, done sync.WaitGroup
		var calls, accepted atomic.Int32
		ready.Add(callers)
		for range callers {
			done.Go(func() {
				ready.Done()
				<-start
				if executor.DoOrDiscard(func() { calls.Add(1) }) {
					accepted.Add(1)
				}
			})
		}
		ready.Wait()
		close(start)
		done.Wait()
		assert.Equal(t, int32(1), calls.Load())
		assert.Equal(t, int32(1), accepted.Load())
	}
}

func BenchmarkLessExecutor(b *testing.B) {
	exec := NewLessExecutor(time.Millisecond)
	for b.Loop() {
		exec.DoOrDiscard(func() {
		})
	}
}
