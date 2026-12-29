package syncx

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

const limit = 10

func TestPoolGet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stack := NewPool(limit, create, destroy)
		for range limit {
			go func() { assert.Equal(t, 1, stack.Get()) }()
		}
		synctest.Wait()
	})
}

func TestPoolPopTooMany(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stack := NewPool(limit, create, destroy)
		for range limit {
			stack.Get()
		}
		var got any
		go func() { got = stack.Get() }()
		synctest.Wait()
		assert.Nil(t, got)
		stack.Put(42)
		synctest.Wait()
		assert.Equal(t, 42, got)
	})
}

func TestPoolPopFirst(t *testing.T) {
	var value int32
	stack := NewPool(limit, func() any {
		return atomic.AddInt32(&value, 1)
	}, destroy)

	for i := 0; i < 100; i++ {
		v := stack.Get().(int32)
		assert.Equal(t, 1, int(v))
		stack.Put(v)
	}
}

func TestPoolWithMaxAge(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var value int32
		stack := NewPool(limit, func() any {
			return atomic.AddInt32(&value, 1)
		}, destroy, WithMaxAge(time.Millisecond))

		v1 := stack.Get().(int32)
		// put nil should not matter
		stack.Put(nil)
		stack.Put(v1)
		time.Sleep(time.Millisecond * 10)
		v2 := stack.Get().(int32)
		assert.NotEqual(t, v1, v2)
	})
}

func TestNewPoolPanics(t *testing.T) {
	assert.Panics(t, func() {
		NewPool(0, create, destroy)
	})
}

func create() any {
	return 1
}

func destroy(_ any) {
}

func TestPoolCreateFailure(t *testing.T) {
	for _, failure := range []string{"nil", "panic"} {
		t.Run(failure, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				p := NewPool(1, func() any {
					calls++
					if calls == 1 {
						if failure == "panic" {
							panic("factory")
						}
						return nil
					}
					return 42
				}, destroy)

				if failure == "panic" {
					assert.PanicsWithValue(t, "factory", func() { p.Get() })
				} else {
					assert.Nil(t, p.Get())
				}
				assert.Equal(t, 1, calls)

				result := make(chan any, 1)
				go func() { result <- p.Get() }()
				synctest.Wait()
				select {
				case got := <-result:
					assert.Equal(t, 42, got)
				default:
					p.Put(1)
					<-result
					t.Error("Get blocked after factory failure")
				}
			})
		})
	}
}

func TestPoolFailedReplacement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		p := NewPool(1, func() any {
			calls++
			if calls == 2 {
				return nil
			}
			return calls
		}, destroy, WithMaxAge(time.Second))
		item := p.Get()
		results := make(chan any, 2)
		for range 2 {
			go func() { results <- p.Get() }()
		}
		synctest.Wait()
		assert.Empty(t, results)

		// Model a returned item that expired before the waiter acquired the lock.
		p.lock.Lock()
		p.head = &node{item: item, lastUsed: -1 << 62}
		p.cond.Signal()
		p.lock.Unlock()
		synctest.Wait()

		if !assert.Len(t, results, 2) {
			p.Put(1)
			p.Put(2)
			return
		}
		assert.ElementsMatch(t, []any{nil, 3}, []any{<-results, <-results})
	})
}
