package syncx

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestTimeoutLimit(t *testing.T) {
	tests := []struct {
		name     string
		interval time.Duration
	}{
		{
			name: "no wait",
		},
		{
			name:     "wait",
			interval: time.Millisecond * 100,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				limit := NewTimeoutLimit(2)
				assert.Nil(t, limit.Borrow(time.Millisecond*200))
				assert.Nil(t, limit.Borrow(time.Millisecond*200))

				start := time.Now()
				go func() {
					time.Sleep(test.interval)
					assert.Nil(t, limit.Return())
				}()

				assert.Nil(t, limit.Borrow(time.Second))
				assert.Equal(t, test.interval, time.Since(start))
				assert.Equal(t, ErrTimeout, limit.Borrow(time.Millisecond*100))
				assert.Nil(t, limit.Return())
				assert.Nil(t, limit.Return())
				assert.Equal(t, ErrLimitReturn, limit.Return())
			})
		})
	}
}

func TestTimeoutLimitZeroCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limit := NewTimeoutLimit(0)
		result := make(chan error, 1)
		start := time.Now()
		go func() {
			result <- limit.Borrow(time.Second)
		}()
		synctest.Wait()

		assert.ErrorIs(t, limit.Return(), ErrLimitReturn)
		assert.ErrorIs(t, <-result, ErrTimeout)
		assert.Equal(t, time.Second, time.Since(start))
	})
}

func TestTimeoutLimitMultipleWaiters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limit := NewTimeoutLimit(1)
		assert.True(t, limit.TryBorrow())

		results := make(chan error, 2)
		for range 2 {
			go func() {
				results <- limit.Borrow(time.Second)
			}()
		}
		synctest.Wait()

		assert.NoError(t, limit.Return())
		assert.NoError(t, <-results)
		assert.ErrorIs(t, <-results, ErrTimeout)
		assert.NoError(t, limit.Return())
		assert.ErrorIs(t, limit.Return(), ErrLimitReturn)
	})
}
