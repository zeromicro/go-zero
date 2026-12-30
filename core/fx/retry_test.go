package fx

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestRetry(t *testing.T) {
	assert.NotNil(t, DoWithRetry(func() error {
		return errors.New("any")
	}))

	times1 := 0
	assert.Nil(t, DoWithRetry(func() error {
		times1++
		if times1 == defaultRetryTimes {
			return nil
		}
		return errors.New("any")
	}))

	times2 := 0
	assert.NotNil(t, DoWithRetry(func() error {
		times2++
		if times2 == defaultRetryTimes+1 {
			return nil
		}
		return errors.New("any")
	}))

	total := 2 * defaultRetryTimes
	times3 := 0
	assert.Nil(t, DoWithRetry(func() error {
		times3++
		if times3 == total {
			return nil
		}
		return errors.New("any")
	}, WithRetry(total)))
}

func TestRetryWithTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		assert.Nil(t, DoWithRetry(func() error {
			return nil
		}, WithTimeout(time.Millisecond*500)))

		times1 := 0
		assert.Nil(t, DoWithRetry(func() error {
			times1++
			if times1 == 1 {
				return errors.New("any ")
			}
			time.Sleep(time.Millisecond * 150)
			return nil
		}, WithTimeout(time.Millisecond*250)))

		total := defaultRetryTimes
		times2 := 0
		assert.Nil(t, DoWithRetry(func() error {
			times2++
			if times2 == total {
				return nil
			}
			time.Sleep(time.Millisecond * 50)
			return errors.New("any")
		}, WithTimeout(time.Millisecond*50*(time.Duration(total)+2))))

		assert.NotNil(t, DoWithRetry(func() error {
			return errors.New("any")
		}, WithTimeout(time.Millisecond*250)))
	})
}

func TestRetryWithInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		times1 := 0
		assert.NotNil(t, DoWithRetry(func() error {
			times1++
			if times1 == 1 {
				return errors.New("any")
			}
			time.Sleep(time.Millisecond * 150)
			return nil
		}, WithTimeout(time.Millisecond*250), WithInterval(time.Millisecond*150)))

		times2 := 0
		assert.NotNil(t, DoWithRetry(func() error {
			times2++
			if times2 == 2 {
				return nil
			}
			time.Sleep(time.Millisecond * 150)
			return errors.New("any ")
		}, WithTimeout(time.Millisecond*250), WithInterval(time.Millisecond*150)))
	})
}

func TestRetryWaitsOnlyBetweenAttempts(t *testing.T) {
	const interval = 100 * time.Millisecond
	failure := errors.New("operation failed")

	for _, tc := range []struct {
		name         string
		attempts     int
		timeout      time.Duration
		wantCalls    int
		wantElapsed  time.Duration
		wantDeadline bool
	}{
		{"single attempt", 1, 0, 1, 0, false},
		{"three attempts", 3, 0, 3, 2 * interval, false},
		{"deadline after last failure", 1, interval / 2, 1, 0, false},
		{"deadline between attempts", 3, interval / 2, 1, interval / 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				var calls int
				err := DoWithRetry(func() error {
					calls++
					return failure
				}, WithRetry(tc.attempts), WithInterval(interval), WithTimeout(tc.timeout))

				assert.Equal(t, tc.wantCalls, calls)
				assert.Equal(t, tc.wantElapsed, time.Since(start))
				assert.ErrorIs(t, err, failure)
				assert.Equal(t, tc.wantDeadline, errors.Is(err, context.DeadlineExceeded))
			})
		})
	}
}

func TestRetryWithWithIgnoreErrors(t *testing.T) {
	ignoreErr1 := errors.New("ignore error1")
	ignoreErr2 := errors.New("ignore error2")
	ignoreErrs := []error{ignoreErr1, ignoreErr2}

	assert.Nil(t, DoWithRetry(func() error {
		return ignoreErr1
	}, WithIgnoreErrors(ignoreErrs)))

	assert.Nil(t, DoWithRetry(func() error {
		return ignoreErr2
	}, WithIgnoreErrors(ignoreErrs)))

	assert.NotNil(t, DoWithRetry(func() error {
		return errors.New("any")
	}))
}

func TestRetryCtx(t *testing.T) {
	t.Run("does not call fn when context is already canceled", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			var calls int
			err := DoWithRetryCtx(ctx, func(context.Context, int) error {
				calls++
				return nil
			})

			synctest.Wait()
			assert.Zero(t, calls)
			assert.ErrorIs(t, err, context.Canceled)
		})
	})

	t.Run("with timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			assert.NotNil(t, DoWithRetryCtx(context.Background(), func(ctx context.Context, retryCount int) error {
				if retryCount == 0 {
					return errors.New("any")
				}
				time.Sleep(time.Millisecond * 150)
				return nil
			}, WithTimeout(time.Millisecond*250), WithInterval(time.Millisecond*150)))

			assert.NotNil(t, DoWithRetryCtx(context.Background(), func(ctx context.Context, retryCount int) error {
				if retryCount == 1 {
					return nil
				}
				time.Sleep(time.Millisecond * 150)
				return errors.New("any ")
			}, WithTimeout(time.Millisecond*250), WithInterval(time.Millisecond*150)))
		})
	})

	t.Run("timeout cancels the ctx passed to fn", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fnErr := make(chan error, 1)
			err := DoWithRetryCtx(context.Background(), func(ctx context.Context, retryCount int) error {
				select {
				case <-ctx.Done():
				case <-time.After(time.Second):
				}
				fnErr <- ctx.Err()
				return ctx.Err()
			}, WithTimeout(time.Millisecond*50))
			assert.ErrorIs(t, err, context.DeadlineExceeded)
			assert.ErrorIs(t, <-fnErr, context.DeadlineExceeded)
		})
	})

	t.Run("with deadline exceeded", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(time.Millisecond*250))
			defer cancel()

			var times int
			assert.Error(t, DoWithRetryCtx(ctx, func(ctx context.Context, retryCount int) error {
				times++
				time.Sleep(time.Millisecond * 150)
				return errors.New("any")
			}, WithInterval(time.Millisecond*150)))
			assert.Equal(t, 1, times)
		})
	})

	t.Run("with deadline not exceeded", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(time.Millisecond*250))
			defer cancel()

			var times int
			assert.NoError(t, DoWithRetryCtx(ctx, func(ctx context.Context, retryCount int) error {
				times++
				if times == defaultRetryTimes {
					return nil
				}

				time.Sleep(time.Millisecond * 50)
				return errors.New("any")
			}))
			assert.Equal(t, defaultRetryTimes, times)
		})
	})
}

func TestRetryNonPositiveTimes(t *testing.T) {
	failure := errors.New("operation failed")
	for _, times := range []int{0, -1} {
		var calls int
		err := DoWithRetry(func() error {
			calls++
			return failure
		}, WithRetry(times))
		assert.Equal(t, 1, calls, "times=%d", times)
		assert.ErrorIs(t, err, failure, "times=%d", times)

		var attempts []int
		err = DoWithRetryCtx(context.Background(), func(_ context.Context, retryCount int) error {
			attempts = append(attempts, retryCount)
			return failure
		}, WithRetry(times))
		assert.Equal(t, []int{0}, attempts, "times=%d", times)
		assert.ErrorIs(t, err, failure, "times=%d", times)
	}
}
