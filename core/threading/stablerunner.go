package threading

import (
	"errors"
	"runtime"
	"sync"
)

const factor = 10

var (
	// ErrRunnerClosed indicates that the runner has closed.
	ErrRunnerClosed = errors.New("runner closed")
	// ErrHandlerPanic indicates that the handler failed to return a result.
	ErrHandlerPanic = errors.New("stable runner handler panicked")
)

type stableResult[O any] struct {
	value O
	err   error
}

type stableSlot[O any] struct {
	value chan stableResult[O]
	lock  sync.Mutex
}

// StableRunner is a runner that guarantees messages are taken out with the pushed order.
// This runner is typically useful for Kafka consumers with parallel processing.
type StableRunner[I, O any] struct {
	handle        func(I) O
	consumedIndex uint64
	writtenIndex  uint64
	ring          []stableSlot[O]
	pushLock      sync.Mutex
	pending       sync.WaitGroup
	runner        *TaskRunner
	done          chan struct{}
}

// StableRunnerOption configures a StableRunner.
type StableRunnerOption func(*stableRunnerOptions)

type stableRunnerOptions struct {
	workers int
}

// WithWorkers sets the maximum number of concurrent StableRunner workers.
// Values less than one select a single worker.
func WithWorkers(workers int) StableRunnerOption {
	return func(opts *stableRunnerOptions) {
		opts.workers = max(1, workers)
	}
}

// NewStableRunner returns a StableRunner with one worker per logical CPU by default.
func NewStableRunner[I, O any](fn func(I) O, opts ...StableRunnerOption) *StableRunner[I, O] {
	options := stableRunnerOptions{workers: runtime.NumCPU()}
	for _, opt := range opts {
		opt(&options)
	}

	ring := make([]stableSlot[O], options.workers*factor)
	for i := range ring {
		ring[i].value = make(chan stableResult[O], 1)
	}

	return &StableRunner[I, O]{
		handle: fn,
		ring:   ring,
		runner: NewTaskRunner(options.workers),
		done:   make(chan struct{}),
	}
}

// Get returns the next result in push order. If the handler panics, Get
// returns the zero value and ErrHandlerPanic for that input.
// Use one consumer and keep calling Get until it returns ErrRunnerClosed.
func (r *StableRunner[I, O]) Get() (O, error) {
	slot := &r.ring[r.consumedIndex%uint64(len(r.ring))]
	var result stableResult[O]
	select {
	case result = <-slot.value:
	case <-r.done:
		// Closing done publishes the final writtenIndex.
		if r.consumedIndex == r.writtenIndex {
			var zero O
			return zero, ErrRunnerClosed
		}
		result = <-slot.value
	}

	r.consumedIndex++
	r.pending.Done()
	return result.value, result.err
}

// Push schedules v for processing. It may block until a worker or buffer
// slot becomes available. Concurrent pushes are ordered by admission.
// A Push racing with Wait is either included in Wait or returns ErrRunnerClosed.
func (r *StableRunner[I, O]) Push(v I) error {
	r.pushLock.Lock()
	defer r.pushLock.Unlock()

	select {
	case <-r.done:
		return ErrRunnerClosed
	default:
	}

	slot := &r.ring[r.writtenIndex%uint64(len(r.ring))]
	r.writtenIndex++
	r.pending.Add(1)
	slot.lock.Lock()
	r.runner.Schedule(func() {
		defer slot.lock.Unlock()
		// Publish one result even when the panic unwinds to TaskRunner.
		result := stableResult[O]{err: ErrHandlerPanic}
		defer func() { slot.value <- result }()
		result.value = r.handle(v)
		result.err = nil
	})

	return nil
}

// Wait closes the runner and waits for all accepted tasks to finish and
// their results to be consumed. Keep a consumer running while pushing and
// waiting if any results remain unread.
func (r *StableRunner[I, O]) Wait() {
	r.pushLock.Lock()
	select {
	case <-r.done:
	default:
		close(r.done)
	}
	r.pushLock.Unlock()

	r.runner.Wait()
	r.pending.Wait()
}
