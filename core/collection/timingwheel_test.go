package collection

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/lang"
	"github.com/zeromicro/go-zero/core/stringx"
	"github.com/zeromicro/go-zero/core/syncx"
	"github.com/zeromicro/go-zero/core/timex"
)

const testStep = time.Minute

func TestNewTimingWheel(t *testing.T) {
	_, err := NewTimingWheel(0, 10, func(key, value any) {})
	assert.NotNil(t, err)
}

func TestTimingWheel_Drain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ticker := timex.NewFakeTicker()
		tw, _ := NewTimingWheelWithTicker(testStep, 10, func(k, v any) {
		}, ticker)
		tw.SetTimer("first", 3, testStep*4)
		tw.SetTimer("second", 5, testStep*7)
		tw.SetTimer("third", 7, testStep*7)
		var keys []string
		var vals []int
		var lock sync.Mutex
		var wg sync.WaitGroup
		wg.Add(3)
		tw.Drain(func(key, value any) {
			lock.Lock()
			defer lock.Unlock()
			keys = append(keys, key.(string))
			vals = append(vals, value.(int))
			wg.Done()
		})
		wg.Wait()
		sort.Strings(keys)
		sort.Ints(vals)
		assert.Equal(t, 3, len(keys))
		assert.EqualValues(t, []string{"first", "second", "third"}, keys)
		assert.EqualValues(t, []int{3, 5, 7}, vals)
		var count int
		tw.Drain(func(key, value any) {
			count++
		})
		synctest.Wait()
		assert.Equal(t, 0, count)
		tw.Stop()
		assert.Equal(t, ErrClosed, tw.Drain(func(key, value any) {}))
	})
}

func TestTimingWheel_SetTimerAfterDrain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var count int32
		tw, _ := NewTimingWheel(testStep, 10, func(key, value any) {
			assert.Equal(t, "foo", key)
			assert.Equal(t, 2, value)
			atomic.AddInt32(&count, 1)
		})
		defer tw.Stop()

		tw.SetTimer("foo", 1, testStep*4)
		drained := make(chan lang.PlaceholderType)
		tw.Drain(func(key, value any) {
			assert.Equal(t, "foo", key)
			assert.Equal(t, 1, value)
			close(drained)
		})
		<-drained

		tw.SetTimer("foo", 2, testStep*4)
		time.Sleep(4 * testStep)
		synctest.Wait()
		assert.Equal(t, int32(1), atomic.LoadInt32(&count))
	})
}

func TestTimingWheel_SetTimerSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		run := syncx.NewAtomicBool()
		tw, _ := NewTimingWheel(testStep, 10, func(k, v any) {
			assert.True(t, run.CompareAndSwap(false, true))
			assert.Equal(t, "any", k)
			assert.Equal(t, 3, v.(int))
		})
		defer tw.Stop()
		tw.SetTimer("any", 3, testStep>>1)
		time.Sleep(testStep)
		synctest.Wait()
		assert.True(t, run.True())
	})
}

func TestTimingWheel_SetTimerTwice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		run := syncx.NewAtomicBool()
		tw, _ := NewTimingWheel(testStep, 10, func(k, v any) {
			assert.True(t, run.CompareAndSwap(false, true))
			assert.Equal(t, "any", k)
			assert.Equal(t, 5, v.(int))
		})
		defer tw.Stop()
		tw.SetTimer("any", 3, testStep*4)
		tw.SetTimer("any", 5, testStep*7)
		time.Sleep(6 * testStep)
		synctest.Wait()
		assert.False(t, run.True())
		time.Sleep(testStep)
		synctest.Wait()
		assert.True(t, run.True())
	})
}

func TestTimingWheel_SetTimerWrongDelay(t *testing.T) {
	ticker := timex.NewFakeTicker()
	tw, _ := NewTimingWheelWithTicker(testStep, 10, func(k, v any) {}, ticker)
	defer tw.Stop()
	assert.NotPanics(t, func() {
		tw.SetTimer("any", 3, -testStep)
	})
}

func TestTimingWheel_SetTimerAfterClose(t *testing.T) {
	ticker := timex.NewFakeTicker()
	tw, _ := NewTimingWheelWithTicker(testStep, 10, func(k, v any) {}, ticker)
	tw.Stop()
	assert.Equal(t, ErrClosed, tw.SetTimer("any", 3, testStep))
}

func TestTimingWheel_MoveTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		run := syncx.NewAtomicBool()
		tw, _ := NewTimingWheel(testStep, 3, func(k, v any) {
			assert.True(t, run.CompareAndSwap(false, true))
			assert.Equal(t, "any", k)
			assert.Equal(t, 3, v.(int))
		})
		tw.SetTimer("any", 3, testStep*4)
		tw.MoveTimer("any", testStep*7)
		tw.MoveTimer("any", -testStep)
		tw.MoveTimer("none", testStep)
		time.Sleep(6 * testStep)
		synctest.Wait()
		assert.False(t, run.True())
		time.Sleep(testStep)
		synctest.Wait()
		assert.True(t, run.True())
		tw.Stop()
		assert.Equal(t, ErrClosed, tw.MoveTimer("any", time.Millisecond))
	})
}

func TestTimingWheel_MoveTimerSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ticker := timex.NewFakeTicker()
		var runs int
		tw, err := NewTimingWheelWithTicker(testStep, 8, func(k, v any) {
			runs++
			assert.Equal(t, "any", k)
			assert.Equal(t, 3, v)
		}, ticker)
		require.NoError(t, err)
		defer tw.Stop()

		// Place the original deadline in the slot just scanned.
		ticker.Tick()
		synctest.Wait()
		require.NoError(t, tw.SetTimer("any", 3, 8*testStep))
		require.NoError(t, tw.MoveTimer("any", testStep/2))
		synctest.Wait()
		require.Zero(t, runs)

		ticker.Tick()
		synctest.Wait()
		require.Equal(t, 1, runs)

		// Passing the original deadline must not trigger a second callback.
		for range 8 {
			ticker.Tick()
		}
		synctest.Wait()
		require.Equal(t, 1, runs)
	})
}

// Exercise concurrent entry reads and writes under the race detector (#5922).
func TestTimingWheel_MoveTimerSoonRace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ticker := timex.NewFakeTicker()
		var values []any
		tw, err := NewTimingWheelWithTicker(testStep, 8, func(k, v any) {
			values = append(values, v)
		}, ticker)
		require.NoError(t, err)
		defer tw.Stop()

		const updates = 200
		for i := range updates {
			tw.SetTimer("job", i, 5*testStep)
			tw.MoveTimer("job", testStep/2)
			tw.SetTimer("job", -i, 5*testStep)
		}
		for range 4 {
			ticker.Tick()
		}
		synctest.Wait()
		require.Empty(t, values)
		ticker.Tick()
		synctest.Wait()
		require.Equal(t, []any{1 - updates}, values)
	})
}

func TestTimingWheel_MoveTimerEarlier(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		run := syncx.NewAtomicBool()
		tw, _ := NewTimingWheel(testStep, 10, func(k, v any) {
			assert.True(t, run.CompareAndSwap(false, true))
			assert.Equal(t, "any", k)
			assert.Equal(t, 3, v.(int))
		})
		defer tw.Stop()
		tw.SetTimer("any", 3, testStep*4)
		tw.MoveTimer("any", testStep*2)
		time.Sleep(2 * testStep)
		synctest.Wait()
		assert.True(t, run.True())
	})
}

func TestTimingWheel_RemoveTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tw, _ := NewTimingWheel(testStep, 10, func(k, v any) { t.Error("removed timer fired") })
		tw.SetTimer("any", 3, testStep)
		assert.NotPanics(t, func() {
			tw.RemoveTimer("any")
			tw.RemoveTimer("none")
			tw.RemoveTimer(nil)
		})
		time.Sleep(5 * testStep)
		synctest.Wait()
		tw.Stop()
		assert.Equal(t, ErrClosed, tw.RemoveTimer("any"))
	})
}

func TestTimingWheel_SetTimer(t *testing.T) {
	tests := []struct {
		slots int
		setAt time.Duration
	}{
		{
			slots: 5,
			setAt: 5,
		},
		{
			slots: 5,
			setAt: 7,
		},
		{
			slots: 5,
			setAt: 10,
		},
		{
			slots: 5,
			setAt: 12,
		},
		{
			slots: 5,
			setAt: 7,
		},
		{
			slots: 5,
			setAt: 10,
		},
		{
			slots: 5,
			setAt: 12,
		},
	}

	for _, test := range tests {
		test := test
		t.Run(stringx.RandId(), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var count int32
				ticker := timex.NewFakeTicker()
				tick := func() {
					atomic.AddInt32(&count, 1)
					ticker.Tick()
					synctest.Wait()
				}
				var actual int32
				done := make(chan lang.PlaceholderType)
				tw, err := NewTimingWheelWithTicker(testStep, test.slots, func(key, value any) {
					assert.Equal(t, 1, key.(int))
					assert.Equal(t, 2, value.(int))
					actual = atomic.LoadInt32(&count)
					close(done)
				}, ticker)
				assert.Nil(t, err)
				defer tw.Stop()

				tw.SetTimer(1, 2, testStep*test.setAt)

				for {
					select {
					case <-done:
						assert.Equal(t, int32(test.setAt), actual)
						return
					default:
						tick()
					}
				}
			})
		})
	}
}

func TestTimingWheel_SetAndMoveThenStart(t *testing.T) {
	tests := []struct {
		slots  int
		setAt  time.Duration
		moveAt time.Duration
	}{
		{
			slots:  5,
			setAt:  3,
			moveAt: 5,
		},
		{
			slots:  5,
			setAt:  3,
			moveAt: 7,
		},
		{
			slots:  5,
			setAt:  3,
			moveAt: 10,
		},
		{
			slots:  5,
			setAt:  3,
			moveAt: 12,
		},
		{
			slots:  5,
			setAt:  5,
			moveAt: 7,
		},
		{
			slots:  5,
			setAt:  5,
			moveAt: 10,
		},
		{
			slots:  5,
			setAt:  5,
			moveAt: 12,
		},
	}

	for _, test := range tests {
		test := test
		t.Run(stringx.RandId(), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var count int32
				ticker := timex.NewFakeTicker()
				tick := func() {
					atomic.AddInt32(&count, 1)
					ticker.Tick()
					synctest.Wait()
				}
				var actual int32
				done := make(chan lang.PlaceholderType)
				tw, err := NewTimingWheelWithTicker(testStep, test.slots, func(key, value any) {
					actual = atomic.LoadInt32(&count)
					close(done)
				}, ticker)
				assert.Nil(t, err)
				defer tw.Stop()

				tw.SetTimer(1, 2, testStep*test.setAt)
				tw.MoveTimer(1, testStep*test.moveAt)

				for {
					select {
					case <-done:
						assert.Equal(t, int32(test.moveAt), actual)
						return
					default:
						tick()
					}
				}
			})
		})
	}
}

func TestTimingWheel_SetAndMoveTwice(t *testing.T) {
	tests := []struct {
		slots       int
		setAt       time.Duration
		moveAt      time.Duration
		moveAgainAt time.Duration
	}{
		{
			slots:       5,
			setAt:       3,
			moveAt:      5,
			moveAgainAt: 10,
		},
		{
			slots:       5,
			setAt:       3,
			moveAt:      7,
			moveAgainAt: 12,
		},
		{
			slots:       5,
			setAt:       3,
			moveAt:      10,
			moveAgainAt: 15,
		},
		{
			slots:       5,
			setAt:       3,
			moveAt:      12,
			moveAgainAt: 17,
		},
		{
			slots:       5,
			setAt:       5,
			moveAt:      7,
			moveAgainAt: 12,
		},
		{
			slots:       5,
			setAt:       5,
			moveAt:      10,
			moveAgainAt: 17,
		},
		{
			slots:       5,
			setAt:       5,
			moveAt:      12,
			moveAgainAt: 17,
		},
	}

	for _, test := range tests {
		test := test
		t.Run(stringx.RandId(), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var count int32
				ticker := timex.NewFakeTicker()
				tick := func() {
					atomic.AddInt32(&count, 1)
					ticker.Tick()
					synctest.Wait()
				}
				var actual int32
				done := make(chan lang.PlaceholderType)
				tw, err := NewTimingWheelWithTicker(testStep, test.slots, func(key, value any) {
					actual = atomic.LoadInt32(&count)
					close(done)
				}, ticker)
				assert.Nil(t, err)
				defer tw.Stop()

				tw.SetTimer(1, 2, testStep*test.setAt)
				tw.MoveTimer(1, testStep*test.moveAt)
				tw.MoveTimer(1, testStep*test.moveAgainAt)

				for {
					select {
					case <-done:
						assert.Equal(t, int32(test.moveAgainAt), actual)
						return
					default:
						tick()
					}
				}
			})
		})
	}
}

func TestTimingWheel_ElapsedAndSet(t *testing.T) {
	tests := []struct {
		slots   int
		elapsed time.Duration
		setAt   time.Duration
	}{
		{
			slots:   5,
			elapsed: 3,
			setAt:   5,
		},
		{
			slots:   5,
			elapsed: 3,
			setAt:   7,
		},
		{
			slots:   5,
			elapsed: 3,
			setAt:   10,
		},
		{
			slots:   5,
			elapsed: 3,
			setAt:   12,
		},
		{
			slots:   5,
			elapsed: 5,
			setAt:   7,
		},
		{
			slots:   5,
			elapsed: 5,
			setAt:   10,
		},
		{
			slots:   5,
			elapsed: 5,
			setAt:   12,
		},
	}

	for _, test := range tests {
		test := test
		t.Run(stringx.RandId(), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var count int32
				ticker := timex.NewFakeTicker()
				tick := func() {
					atomic.AddInt32(&count, 1)
					ticker.Tick()
					synctest.Wait()
				}
				var actual int32
				done := make(chan lang.PlaceholderType)
				tw, err := NewTimingWheelWithTicker(testStep, test.slots, func(key, value any) {
					actual = atomic.LoadInt32(&count)
					close(done)
				}, ticker)
				assert.Nil(t, err)
				defer tw.Stop()

				for i := 0; i < int(test.elapsed); i++ {
					tick()
				}

				tw.SetTimer(1, 2, testStep*test.setAt)

				for {
					select {
					case <-done:
						assert.Equal(t, int32(test.elapsed+test.setAt), actual)
						return
					default:
						tick()
					}
				}
			})
		})
	}
}

func TestTimingWheel_ElapsedAndSetThenMove(t *testing.T) {
	tests := []struct {
		slots   int
		elapsed time.Duration
		setAt   time.Duration
		moveAt  time.Duration
	}{
		{
			slots:   5,
			elapsed: 3,
			setAt:   5,
			moveAt:  10,
		},
		{
			slots:   5,
			elapsed: 3,
			setAt:   7,
			moveAt:  12,
		},
		{
			slots:   5,
			elapsed: 3,
			setAt:   10,
			moveAt:  15,
		},
		{
			slots:   5,
			elapsed: 3,
			setAt:   12,
			moveAt:  16,
		},
		{
			slots:   5,
			elapsed: 5,
			setAt:   7,
			moveAt:  12,
		},
		{
			slots:   5,
			elapsed: 5,
			setAt:   10,
			moveAt:  15,
		},
		{
			slots:   5,
			elapsed: 5,
			setAt:   12,
			moveAt:  17,
		},
	}

	for _, test := range tests {
		test := test
		t.Run(stringx.RandId(), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var count int32
				ticker := timex.NewFakeTicker()
				tick := func() {
					atomic.AddInt32(&count, 1)
					ticker.Tick()
					synctest.Wait()
				}
				var actual int32
				done := make(chan lang.PlaceholderType)
				tw, err := NewTimingWheelWithTicker(testStep, test.slots, func(key, value any) {
					actual = atomic.LoadInt32(&count)
					close(done)
				}, ticker)
				assert.Nil(t, err)
				defer tw.Stop()

				for i := 0; i < int(test.elapsed); i++ {
					tick()
				}

				tw.SetTimer(1, 2, testStep*test.setAt)
				tw.MoveTimer(1, testStep*test.moveAt)

				for {
					select {
					case <-done:
						assert.Equal(t, int32(test.elapsed+test.moveAt), actual)
						return
					default:
						tick()
					}
				}
			})
		})
	}
}

func TestTimingWheel_MoveTimerAfterTicks(t *testing.T) {
	tests := []struct {
		slots  int
		setAt  int
		ticks  int
		moveAt int
	}{
		{slots: 6, setAt: 20, ticks: 3, moveAt: 14},
		{slots: 12, setAt: 18, ticks: 4, moveAt: 23},
		{slots: 3, setAt: 2, ticks: 1, moveAt: 6},
		{slots: 3, setAt: 4, ticks: 1, moveAt: 1},
		{slots: 5, setAt: 7, ticks: 2, moveAt: 3},
		{slots: 5, setAt: 9, ticks: 6, moveAt: 8},
	}

	for _, test := range tests {
		name := fmt.Sprintf("slots=%d/set=%d/ticks=%d/move=%d", test.slots, test.setAt, test.ticks, test.moveAt)
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ticker := timex.NewFakeTicker()
				var runs int
				tw, err := NewTimingWheelWithTicker(testStep, test.slots, func(key, value any) {
					runs++
				}, ticker)
				require.NoError(t, err)
				defer tw.Stop()

				tick := func() {
					ticker.Tick()
					synctest.Wait()
				}

				require.NoError(t, tw.SetTimer(1, 2, testStep*time.Duration(test.setAt)))
				for range test.ticks {
					tick()
				}
				require.Zero(t, runs)

				require.NoError(t, tw.MoveTimer(1, testStep*time.Duration(test.moveAt)))
				for i := 1; i < test.moveAt; i++ {
					tick()
					require.Zero(t, runs, "tick %d after move", i)
				}

				tick()
				require.Equal(t, 1, runs)

				// Advance past the original deadline to catch duplicate callbacks.
				for range test.setAt {
					tick()
				}
				require.Equal(t, 1, runs)
			})
		})
	}
}

func TestMoveAndRemoveTask(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ticker := timex.NewFakeTicker()
		tick := func(v int) {
			for i := 0; i < v; i++ {
				ticker.Tick()
			}
		}
		var keys []int
		tw, _ := NewTimingWheelWithTicker(testStep, 10, func(k, v any) {
			assert.Equal(t, "any", k)
			assert.Equal(t, 3, v.(int))
			keys = append(keys, v.(int))
			ticker.Done()
		}, ticker)
		defer tw.Stop()
		tw.SetTimer("any", 3, testStep*8)
		tick(6)
		tw.MoveTimer("any", testStep*7)
		tick(3)
		tw.RemoveTimer("any")
		tick(30)
		synctest.Wait()
		assert.Equal(t, 0, len(keys))
	})
}

// TestTimingWheel_DrainClosureBug tests the closure capture bug in drainAll
// Issue: https://github.com/zeromicro/go-zero/issues/5314
func TestTimingWheel_DrainClosureBug(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ticker := timex.NewFakeTicker()
		tw, _ := NewTimingWheelWithTicker(testStep, 10, func(k, v any) {}, ticker)
		defer tw.Stop()

		// Set multiple timers with different values
		for i := 0; i < 10; i++ {
			tw.SetTimer(i, i*10, testStep*5)
		}

		synctest.Wait()

		var mu sync.Mutex
		received := make(map[int]int)
		var wg sync.WaitGroup
		wg.Add(10)

		tw.Drain(func(key, value any) {
			mu.Lock()
			defer mu.Unlock()
			k := key.(int)
			v := value.(int)
			received[k] = v
			wg.Done()
		})

		wg.Wait()

		// Check if all values match their keys
		for k, v := range received {
			expected := k * 10
			assert.Equal(t, expected, v, "key %d should have value %d, got %d", k, expected, v)
		}
	})
}

// TestTimingWheel_RunTasksClosureBug tests the closure capture bug in runTasks
// Issue: https://github.com/zeromicro/go-zero/issues/5314
func TestTimingWheel_RunTasksClosureBug(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ticker := timex.NewFakeTicker()
		var mu sync.Mutex
		executed := make(map[int]int)

		tw, _ := NewTimingWheelWithTicker(testStep, 10, func(k, v any) {
			mu.Lock()
			defer mu.Unlock()
			key := k.(int)
			val := v.(int)
			executed[key] = val
		}, ticker)
		defer tw.Stop()

		// Set multiple timers that should fire in the same tick
		const count = 10
		for i := range count {
			tw.SetTimer(i, i*10, testStep)
		}

		// Advance ticker to trigger tasks
		ticker.Tick()
		synctest.Wait()

		// Verify all tasks executed with correct values
		assert.Equal(t, count, len(executed), "should have executed all tasks")
		for k, v := range executed {
			expected := k * 10
			assert.Equal(t, expected, v, "key %d should have value %d, got %d", k, expected, v)
		}
	})
}

// TestTimingWheel_RunTasksRaceCondition tests for race conditions in runTasks
// This test specifically targets the loop variable capture bug
func TestTimingWheel_RunTasksRaceCondition(t *testing.T) {
	// Run multiple times to increase likelihood of catching the bug
	for attempt := 0; attempt < 10; attempt++ {
		t.Run("", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ticker := timex.NewFakeTicker()
				var mu sync.Mutex
				keyValues := make(map[int][]int)
				var wg sync.WaitGroup

				tw, _ := NewTimingWheelWithTicker(testStep, 10, func(k, v any) {
					// Add small delay to increase chance of race
					time.Sleep(time.Microsecond)
					mu.Lock()
					defer mu.Unlock()
					key := k.(int)
					val := v.(int)
					keyValues[key] = append(keyValues[key], val)
					wg.Done()
				}, ticker)
				defer tw.Stop()

				// Set many timers rapidly to increase chance of race
				count := 50
				wg.Add(count)
				for i := 0; i < count; i++ {
					tw.SetTimer(i, i*100, testStep)
				}

				ticker.Tick()

				done := make(chan struct{})
				go func() {
					wg.Wait()
					close(done)
				}()

				select {
				case <-done:
				case <-time.After(5 * time.Second):
					t.Fatal("timeout waiting for tasks")
				}

				// Check for duplicates or wrong values
				wrongCount := 0
				for key, values := range keyValues {
					assert.Equal(t, 1, len(values), "key %d should only execute once, got %v", key, values)
					if len(values) > 0 {
						expected := key * 100
						if values[0] != expected {
							wrongCount++
							t.Logf("BUG DETECTED: key %d should have value %d, got %d", key, expected, values[0])
						}
					}
				}
				if wrongCount > 0 {
					t.Errorf("Found %d tasks with wrong values due to closure bug", wrongCount)
				}
			})
		})
	}
}

func BenchmarkTimingWheel(b *testing.B) {
	b.ReportAllocs()

	tw, _ := NewTimingWheel(time.Second, 100, func(k, v any) {})
	for i := 0; i < b.N; i++ {
		tw.SetTimer(i, i, time.Second)
		tw.SetTimer(b.N+i, b.N+i, time.Second)
		tw.MoveTimer(i, time.Second*time.Duration(i))
		tw.RemoveTimer(i)
	}
}
