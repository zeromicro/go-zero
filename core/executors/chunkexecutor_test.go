package executors

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestChunkExecutor(t *testing.T) {
	var sizes []int
	executor := NewChunkExecutor(func(items []any) {
		sizes = append(sizes, len(items))
	}, WithChunkBytes(10), WithFlushInterval(time.Minute))

	for i := 0; i < 50; i++ {
		assert.NoError(t, executor.Add(1, 1))
	}
	executor.Wait()
	assert.Equal(t, []int{10, 10, 10, 10, 10}, sizes)
}

func TestChunkExecutorFlushInterval(t *testing.T) {
	const (
		caches   = 10
		size     = 5
		interval = time.Millisecond
	)

	flushed := make(chan int, size)
	executor := NewChunkExecutor(func(items []any) {
		flushed <- len(items)
	}, WithChunkBytes(caches), WithFlushInterval(interval))
	start := delayTicker(executor.executor)

	for i := 0; i < size; i++ {
		executor.Add(1, 1)
	}

	start()
	select {
	case got := <-flushed:
		assert.Equal(t, size, got)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the partial batch")
	}
}

func TestChunkExecutorEmpty(t *testing.T) {
	executor := NewChunkExecutor(func(items []any) {
		t.Error("empty executor should not run tasks")
	}, WithChunkBytes(10), WithFlushInterval(time.Millisecond))
	executor.Wait()
}

func TestChunkExecutorFlush(t *testing.T) {
	const (
		caches = 10
		tasks  = 5
	)

	var wait sync.WaitGroup
	wait.Add(1)
	be := NewChunkExecutor(func(items []any) {
		assert.Equal(t, tasks, len(items))
		wait.Done()
	}, WithChunkBytes(caches), WithFlushInterval(time.Minute))
	for i := 0; i < tasks; i++ {
		be.Add(1, 1)
	}
	be.Flush()
	wait.Wait()
}

func BenchmarkChunkExecutor(b *testing.B) {
	b.ReportAllocs()

	be := NewChunkExecutor(func(tasks []any) {
		time.Sleep(time.Millisecond * time.Duration(len(tasks)))
	})
	for b.Loop() {
		time.Sleep(time.Microsecond * 200)
		be.Add(1, 1)
	}
	be.Flush()
}
