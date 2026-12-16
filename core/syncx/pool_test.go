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
