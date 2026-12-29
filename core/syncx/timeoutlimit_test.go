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
