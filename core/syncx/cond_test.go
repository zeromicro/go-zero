package syncx

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestTimeoutCondWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cond := NewCond()
		done := make(chan struct{})
		go func() {
			cond.Wait()
			close(done)
		}()
		synctest.Wait()
		cond.Signal()
		<-done
	})
}

func TestTimeoutCondWaitTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remaining, ok := NewCond().WaitWithTimeout(500 * time.Millisecond)
		assert.False(t, ok)
		assert.Zero(t, remaining)
	})
}

func TestTimeoutCondWaitTimeoutRemain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cond := NewCond()
		const delay = 200 * time.Millisecond
		go func() {
			time.Sleep(delay)
			cond.Signal()
		}()
		const timeout = 2 * time.Second
		remaining, ok := cond.WaitWithTimeout(timeout)
		assert.True(t, ok)
		assert.Equal(t, timeout-delay, remaining)
	})
}

func TestSignalNoWait(t *testing.T) {
	cond := NewCond()
	cond.Signal()
}
