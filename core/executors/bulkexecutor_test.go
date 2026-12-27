package executors

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestBulkExecutor(t *testing.T) {
	var sizes []int
	executor := NewBulkExecutor(func(items []any) {
		sizes = append(sizes, len(items))
	}, WithBulkTasks(10), WithBulkInterval(time.Minute))

	for i := 0; i < 50; i++ {
		assert.NoError(t, executor.Add(1))
	}
	executor.Wait()
	assert.Equal(t, []int{10, 10, 10, 10, 10}, sizes)
}

func TestBulkExecutorFlushInterval(t *testing.T) {
	const (
		caches   = 10
		size     = 5
		interval = time.Millisecond
	)

	flushed := make(chan int, size)
	executor := NewBulkExecutor(func(items []any) {
		flushed <- len(items)
	}, WithBulkTasks(caches), WithBulkInterval(interval))
	start := delayTicker(executor.executor)

	for i := 0; i < size; i++ {
		executor.Add(1)
	}

	start()
	select {
	case got := <-flushed:
		assert.Equal(t, size, got)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the partial batch")
	}
}

func TestBulkExecutorEmpty(t *testing.T) {
	executor := NewBulkExecutor(func(items []any) {
		t.Error("empty executor should not run tasks")
	}, WithBulkTasks(10), WithBulkInterval(time.Millisecond))
	executor.Wait()
}

func TestBulkExecutorFlush(t *testing.T) {
	const (
		caches = 10
		tasks  = 5
	)

	var wait sync.WaitGroup
	wait.Add(1)
	be := NewBulkExecutor(func(items []any) {
		assert.Equal(t, tasks, len(items))
		wait.Done()
	}, WithBulkTasks(caches), WithBulkInterval(time.Minute))
	for i := 0; i < tasks; i++ {
		be.Add(1)
	}
	be.Flush()
	wait.Wait()
}

func TestBulkExecutorFlushSlowTasks(t *testing.T) {
	const total = 1500
	release := make(chan struct{})
	var count atomic.Int32
	exec := NewBulkExecutor(func(tasks []any) {
		if len(tasks) == 1000 {
			// Keep the full batch in flight until Flush processes the remainder.
			<-release
		}
		count.Add(int32(len(tasks)))
	}, WithBulkTasks(1000), WithBulkInterval(time.Minute))
	for i := 0; i < total; i++ {
		assert.NoError(t, exec.Add(i))
	}

	exec.Flush()
	close(release)
	exec.Wait()
	assert.Equal(t, int32(total), count.Load())
}

func BenchmarkBulkExecutor(b *testing.B) {
	b.ReportAllocs()

	be := NewBulkExecutor(func(tasks []any) {
		time.Sleep(time.Millisecond * time.Duration(len(tasks)))
	})
	for b.Loop() {
		time.Sleep(time.Microsecond * 200)
		be.Add(1)
	}
	be.Flush()
}
