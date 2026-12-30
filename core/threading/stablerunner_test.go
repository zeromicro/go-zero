package threading

import (
	"math/rand"
	"runtime"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestStableRunner(t *testing.T) {
	const workers = 2
	size := workers * factor * 2
	secondStarted := make(chan struct{})
	runner := NewStableRunner(func(v int) float64 {
		// Force the first two tasks to overlap even on a single CPU.
		if v == 1 {
			close(secondStarted)
		} else if v == 0 {
			<-secondStarted
		}
		return float64(v) + 0.5
	}, WithWorkers(workers))

	var waitGroup sync.WaitGroup
	waitGroup.Add(1)
	go func() {
		for i := 0; i < size; i++ {
			assert.NoError(t, runner.Push(i))
		}
		runner.Wait()
		waitGroup.Done()
	}()

	for i := range size {
		value, err := runner.Get()
		assert.NoError(t, err)
		assert.Equal(t, float64(i)+0.5, value)
	}
	waitGroup.Wait()

	assert.Equal(t, ErrRunnerClosed, runner.Push(1))
	_, err := runner.Get()
	assert.Equal(t, ErrRunnerClosed, err)
}

func TestStableRunnerWithWorkers(t *testing.T) {
	for _, tt := range []struct {
		name string
		opts []StableRunnerOption
		want int
	}{
		{"default", nil, runtime.NumCPU()},
		{"single", []StableRunnerOption{WithWorkers(1)}, 1},
		{"multiple", []StableRunnerOption{WithWorkers(3)}, 3},
		{"zero", []StableRunnerOption{WithWorkers(0)}, 1},
		{"negative", []StableRunnerOption{WithWorkers(-1)}, 1},
		{"last wins", []StableRunnerOption{WithWorkers(3), WithWorkers(2)}, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			runner := NewStableRunner(func(v int) int { return v }, tt.opts...)
			assert.Equal(t, tt.want, cap(runner.runner.limitChan))
			assert.Len(t, runner.ring, tt.want*factor)
			for i := range 2 * len(runner.ring) {
				assert.NoError(t, runner.Push(i))
				got, err := runner.Get()
				assert.NoError(t, err)
				assert.Equal(t, i, got)
			}
			runner.Wait()
		})
	}
}

func FuzzStableRunner(f *testing.F) {
	bufSize := runtime.NumCPU() * factor
	f.Add(uint64(bufSize))
	f.Add(uint64(bufSize * 2))
	f.Add(uint64(bufSize - 1))
	f.Add(uint64(bufSize + 1))
	f.Fuzz(func(t *testing.T, n uint64) {
		if n > uint64(4*bufSize) {
			t.Skip()
		}
		synctest.Test(t, func(t *testing.T) {
			runner := NewStableRunner(func(v int) float64 {
				// Vary completion order reproducibly without waiting on the wall clock.
				time.Sleep(time.Duration(3-v%3) * time.Millisecond)
				return float64(v) + 0.5
			})
			go func() {
				for i := range int(n) {
					assert.NoError(t, runner.Push(i))
				}
			}()
			for i := range int(n) {
				value, err := runner.Get()
				assert.NoError(t, err)
				assert.Equal(t, float64(i)+0.5, value)
			}
			runner.Wait()
			assert.Equal(t, ErrRunnerClosed, runner.Push(1))
			_, err := runner.Get()
			assert.Equal(t, ErrRunnerClosed, err)
		})
	})
}

func BenchmarkStableRunner(b *testing.B) {
	runner := NewStableRunner(func(v int) float64 {
		time.Sleep(time.Millisecond * time.Duration(rand.Intn(10)))
		return float64(v) + 0.5
	})

	for i := 0; b.Loop(); i++ {
		_ = runner.Push(i)
		_, _ = runner.Get()
	}
}

func TestStableRunnerHandlerPanic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runner := NewStableRunner(func(v int) int {
			if v == 1 {
				panic("handler failed")
			}
			return v
		}, WithWorkers(1))

		const count = 2 * factor
		finished := make(chan struct{})
		go func() {
			defer close(finished)
			for i := range count {
				assert.NoError(t, runner.Push(i))
			}
			runner.Wait()
		}()

		for i := range count {
			v, err := runner.Get()
			if i == 1 {
				assert.ErrorIs(t, err, ErrHandlerPanic)
				assert.Zero(t, v)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, i, v)
			}
		}
		_, err := runner.Get()
		assert.ErrorIs(t, err, ErrRunnerClosed)
		<-finished
	})
}

func TestStableRunnerWaitDuringPush(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		runner := NewStableRunner(func(v int) int {
			if v == 1 {
				<-release
			}
			return v
		}, WithWorkers(1))
		assert.NoError(t, runner.Push(1))
		go func() {
			assert.NoError(t, runner.Push(2))
		}()
		synctest.Wait() // The second Push is waiting for the only worker.
		finished := make(chan struct{})
		go func() {
			runner.Wait()
			close(finished)
		}()
		close(release)
		<-runner.done
		synctest.Wait()
		select {
		case <-finished:
			t.Fatal("Wait returned before results were consumed")
		default:
		}
		for _, want := range []int{1, 2} {
			v, err := runner.Get()
			assert.NoError(t, err)
			assert.Equal(t, want, v)
		}
		_, err := runner.Get()
		assert.ErrorIs(t, err, ErrRunnerClosed)
		<-finished
		assert.ErrorIs(t, runner.Push(3), ErrRunnerClosed)
		runner.Wait()
	})
}
