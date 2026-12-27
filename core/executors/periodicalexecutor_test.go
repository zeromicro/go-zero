package executors

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/core/timex"
)

const threshold = 10

type container struct {
	tasks   []int
	execute func(tasks any)
}

func newContainer(execute func(tasks any)) *container {
	return &container{execute: execute}
}

func (c *container) AddTask(task any) bool {
	c.tasks = append(c.tasks, task.(int))
	return len(c.tasks) > threshold
}

func (c *container) Execute(tasks any) {
	if c.execute != nil {
		c.execute(tasks)
	}
}

func (c *container) RemoveAll() any {
	tasks := c.tasks
	c.tasks = nil
	return tasks
}

func TestPeriodicalExecutor_Sync(t *testing.T) {
	var done int32
	exec := NewPeriodicalExecutor(time.Second, newContainer(nil))
	exec.Sync(func() {
		atomic.AddInt32(&done, 1)
	})
	assert.Equal(t, int32(1), atomic.LoadInt32(&done))
}

func TestPeriodicalExecutor_QuitGoroutine(t *testing.T) {
	exec := NewPeriodicalExecutor(time.Millisecond, newContainer(nil))
	exec.Add(1)
	assert.Eventually(t, func() bool {
		var idle bool
		exec.Sync(func() { idle = !exec.guarded })
		return idle
	}, time.Second, time.Millisecond)
	proc.Shutdown()
}

func TestPeriodicalExecutor_Bulk(t *testing.T) {
	const total = threshold * 10
	var vals []int
	done := make(chan struct{})
	exec := NewPeriodicalExecutor(time.Millisecond, newContainer(func(tasks any) {
		vals = append(vals, tasks.([]int)...)
		if len(vals) == total {
			close(done)
		}
	}))
	var expect []int
	for i := 0; i < total; i++ {
		exec.Add(i)
		expect = append(expect, i)
	}
	select {
	case <-done:
		assert.Equal(t, expect, vals)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the final batch")
	}
}

func TestPeriodicalExecutor_Panic(t *testing.T) {
	const total = 30
	var executedTasks, expected []int
	done := make(chan struct{})
	executor := NewPeriodicalExecutor(time.Millisecond, newContainer(func(tasks any) {
		batch := tasks.([]int)
		executedTasks = append(executedTasks, batch...)
		if batch[0] == 0 {
			panic("test")
		}
		if len(executedTasks) == total {
			close(done)
		}
	}))
	for i := 0; i < total; i++ {
		executor.Add(i)
		expected = append(expected, i)
	}
	select {
	case <-done:
		assert.Equal(t, expected, executedTasks)
	case <-time.After(time.Second):
		t.Fatal("executor did not finish after panic")
	}
}

func TestPeriodicalExecutor_FlushPanic(t *testing.T) {
	var (
		executedTasks []int
		expected      []int
		lock          sync.Mutex
	)
	executor := NewPeriodicalExecutor(time.Millisecond, newContainer(func(tasks any) {
		tt := tasks.([]int)
		lock.Lock()
		executedTasks = append(executedTasks, tt...)
		lock.Unlock()
		if tt[0] == 0 {
			panic("flush panic")
		}
	}))
	for i := 0; i < 8; i++ {
		executor.Add(i)
		expected = append(expected, i)
	}
	executor.Flush()
	lock.Lock()
	assert.Equal(t, expected, executedTasks)
	lock.Unlock()
}

func TestPeriodicalExecutor_Wait(t *testing.T) {
	const total = 10
	release := make(chan struct{})
	var count atomic.Int32
	executor := NewBulkExecutor(func(tasks []any) {
		if tasks[0] == total-1 {
			<-release
		}
		count.Add(1)
	}, WithBulkTasks(1), WithBulkInterval(time.Second))
	for i := 0; i < total; i++ {
		assert.NoError(t, executor.Add(i))
	}

	// Flush cannot complete the last batch, which is already in flight.
	executor.Flush()
	assert.Equal(t, int32(total-1), count.Load())
	close(release)
	executor.Wait()
	assert.Equal(t, int32(total), count.Load())
}

func TestPeriodicalExecutor_WaitFast(t *testing.T) {
	const total = 3
	var count atomic.Int32
	executor := NewBulkExecutor(func(tasks []any) {
		count.Add(1)
	}, WithBulkTasks(1), WithBulkInterval(10*time.Millisecond))
	for i := 0; i < total; i++ {
		assert.NoError(t, executor.Add(2))
	}
	executor.Flush()
	executor.Wait()
	assert.Equal(t, int32(total), count.Load())
}

func TestPeriodicalExecutor_Deadlock(t *testing.T) {
	executor := NewBulkExecutor(func(tasks []any) {
	}, WithBulkTasks(1), WithBulkInterval(time.Millisecond))
	for i := 0; i < 1e5; i++ {
		executor.Add(1)
	}
}

func TestPeriodicalExecutor_hasTasks(t *testing.T) {
	exec := NewPeriodicalExecutor(time.Millisecond, newContainer(nil))
	assert.False(t, exec.hasTasks(nil))
	assert.True(t, exec.hasTasks(1))
}

// go test -benchtime 10s -bench .
func BenchmarkExecutor(b *testing.B) {
	b.ReportAllocs()

	executor := NewPeriodicalExecutor(time.Second, newContainer(func(any) {
		time.Sleep(500 * time.Millisecond)
	}))
	for b.Loop() {
		executor.Add(1)
	}
}

// delayTicker prevents the first tick from splitting a batch while it is being added.
func delayTicker(pe *PeriodicalExecutor) func() {
	start := make(chan struct{})
	newTicker := pe.newTicker
	pe.newTicker = func(d time.Duration) timex.Ticker {
		<-start
		return newTicker(d)
	}
	return func() { close(start) }
}
