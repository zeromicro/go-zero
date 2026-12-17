package errorx

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
)

var errDummy = errors.New("hello")

func TestAtomicError(t *testing.T) {
	var err AtomicError
	err.Set(errDummy)
	assert.Equal(t, errDummy, err.Load())
}

func TestAtomicErrorSetNil(t *testing.T) {
	var (
		errNil error
		err    AtomicError
	)
	err.Set(errNil)
	assert.Equal(t, errNil, err.Load())
}

func TestAtomicErrorNil(t *testing.T) {
	var err AtomicError
	assert.Nil(t, err.Load())
}

func BenchmarkAtomicError(b *testing.B) {
	var aerr AtomicError
	wg := sync.WaitGroup{}

	b.Run("Load", func(b *testing.B) {
		var done uint32
		wg.Go(func() {
			for {
				if atomic.LoadUint32(&done) != 0 {
					break
				}
				wg.Go(func() {
					aerr.Set(errDummy)
				})
			}
		})
		for b.Loop() {
			_ = aerr.Load()
		}
		atomic.StoreUint32(&done, 1)
		wg.Wait()
	})
	b.Run("Set", func(b *testing.B) {
		var done uint32
		wg.Go(func() {
			for {
				if atomic.LoadUint32(&done) != 0 {
					break
				}
				wg.Go(func() {
					_ = aerr.Load()
				})
			}
		})
		for b.Loop() {
			aerr.Set(errDummy)
		}
		atomic.StoreUint32(&done, 1)
		wg.Wait()
	})
}
