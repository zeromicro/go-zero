package timex

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestRealTickerDoTick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = 10 * time.Millisecond
		ticker := NewTicker(interval)
		defer ticker.Stop()
		start := time.Now()
		for i := 1; i <= 6; i++ {
			assert.Equal(t, start.Add(time.Duration(i)*interval), <-ticker.Chan())
		}
	})
}

func TestFakeTicker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const total = 5
		ticker := NewFakeTicker()
		defer ticker.Stop()

		var count int
		go func() {
			for range ticker.Chan() {
				count++
				if count == total {
					ticker.Done()
				}
			}
		}()

		for range total {
			ticker.Tick()
		}

		assert.Nil(t, ticker.Wait(time.Second))
		assert.Equal(t, total, count)
	})
}

func TestFakeTickerTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ticker := NewFakeTicker()
		defer ticker.Stop()

		assert.ErrorIs(t, ticker.Wait(time.Millisecond), errTimeout)
	})
}
