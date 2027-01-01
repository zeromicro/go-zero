package collection

import (
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/mathx"
)

var errDummy = errors.New("dummy")

func TestCacheSet(t *testing.T) {
	cache, err := NewCache(time.Second*2, WithName("any"))
	assert.Nil(t, err)

	cache.Set("first", "first element")
	cache.SetWithExpire("second", "second element", time.Second*3)

	value, ok := cache.Get("first")
	assert.True(t, ok)
	assert.Equal(t, "first element", value)
	value, ok = cache.Get("second")
	assert.True(t, ok)
	assert.Equal(t, "second element", value)
}

func TestCacheSetWithExpireSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// NewCache starts a permanent stats loop that cannot exit the synctest bubble.
		cache := &Cache{
			data:           make(map[string]any),
			expire:         time.Minute,
			lruCache:       emptyLruCache,
			unstableExpiry: mathx.NewUnstable(expiryDeviation),
			stats:          &cacheStat{},
		}
		tw, err := NewTimingWheel(time.Second, slots, func(k, v any) {
			cache.Del(k.(string))
		})
		require.NoError(t, err)
		defer tw.Stop()
		cache.timingWheel = tw

		cache.Set("key", "old")
		cache.SetWithExpire("key", "new", 500*time.Millisecond)

		// A sub-second update must keep the new value until the first tick.
		time.Sleep(time.Second - time.Nanosecond)
		synctest.Wait()
		value, ok := cache.Get("key")
		require.True(t, ok)
		require.Equal(t, "new", value)

		time.Sleep(time.Nanosecond)
		synctest.Wait()
		_, ok = cache.Get("key")
		assert.False(t, ok)
	})
}

func TestCacheDel(t *testing.T) {
	cache, err := NewCache(time.Second * 2)
	assert.Nil(t, err)

	cache.Set("first", "first element")
	cache.Set("second", "second element")
	cache.Del("first")

	_, ok := cache.Get("first")
	assert.False(t, ok)
	value, ok := cache.Get("second")
	assert.True(t, ok)
	assert.Equal(t, "second element", value)
}

func TestCacheTake(t *testing.T) {
	cache, err := NewCache(time.Second * 2)
	assert.Nil(t, err)
	defer cache.timingWheel.Stop()

	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var count int32
		var wg sync.WaitGroup
		for i := 0; i < 100; i++ {
			wg.Add(1)
			go func() {
				cache.Take("first", func() (any, error) {
					atomic.AddInt32(&count, 1)
					<-release
					return "first element", nil
				})
				wg.Done()
			}()
		}
		synctest.Wait()
		close(release)
		wg.Wait()

		assert.Equal(t, 1, cache.size())
		assert.Equal(t, int32(1), atomic.LoadInt32(&count))
	})
}

func TestCacheTakeExists(t *testing.T) {
	cache, err := NewCache(time.Second * 2)
	assert.Nil(t, err)
	defer cache.timingWheel.Stop()

	var count int32
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			cache.Set("first", "first element")
			cache.Take("first", func() (any, error) {
				atomic.AddInt32(&count, 1)
				return "first element", nil
			})
			wg.Done()
		}()
	}
	wg.Wait()

	assert.Equal(t, 1, cache.size())
	assert.Equal(t, int32(0), atomic.LoadInt32(&count))
}

func TestCacheTakeError(t *testing.T) {
	cache, err := NewCache(time.Second * 2)
	assert.Nil(t, err)
	defer cache.timingWheel.Stop()

	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var count int32
		var wg sync.WaitGroup
		for i := 0; i < 100; i++ {
			wg.Add(1)
			go func() {
				_, err := cache.Take("first", func() (any, error) {
					atomic.AddInt32(&count, 1)
					<-release
					return "", errDummy
				})
				assert.Equal(t, errDummy, err)
				wg.Done()
			}()
		}
		synctest.Wait()
		close(release)
		wg.Wait()

		assert.Equal(t, 0, cache.size())
		assert.Equal(t, int32(1), atomic.LoadInt32(&count))
	})
}

func TestCacheWithLruEvicts(t *testing.T) {
	cache, err := NewCache(time.Minute, WithLimit(3))
	assert.Nil(t, err)

	cache.Set("first", "first element")
	cache.Set("second", "second element")
	cache.Set("third", "third element")
	cache.Set("fourth", "fourth element")

	_, ok := cache.Get("first")
	assert.False(t, ok)
	value, ok := cache.Get("second")
	assert.True(t, ok)
	assert.Equal(t, "second element", value)
	value, ok = cache.Get("third")
	assert.True(t, ok)
	assert.Equal(t, "third element", value)
	value, ok = cache.Get("fourth")
	assert.True(t, ok)
	assert.Equal(t, "fourth element", value)
}

func TestCacheWithLruEvicted(t *testing.T) {
	cache, err := NewCache(time.Minute, WithLimit(3))
	assert.Nil(t, err)

	cache.Set("first", "first element")
	cache.Set("second", "second element")
	cache.Set("third", "third element")
	cache.Set("fourth", "fourth element")

	_, ok := cache.Get("first")
	assert.False(t, ok)
	value, ok := cache.Get("second")
	assert.True(t, ok)
	assert.Equal(t, "second element", value)
	cache.Set("fifth", "fifth element")
	cache.Set("sixth", "sixth element")
	_, ok = cache.Get("third")
	assert.False(t, ok)
	_, ok = cache.Get("fourth")
	assert.False(t, ok)
	value, ok = cache.Get("second")
	assert.True(t, ok)
	assert.Equal(t, "second element", value)
}

func TestKeyLruRemove(t *testing.T) {
	tests := []struct {
		name      string
		keys      []string
		removeKey string
		want      []string
		wantEvict []string
	}{
		{
			name:      "remove existing key",
			keys:      []string{"first", "second", "third"},
			removeKey: "second",
			want:      []string{"first", "third"},
			wantEvict: []string{"second"},
		},
		{
			name:      "remove missing key",
			keys:      []string{"first", "second"},
			removeKey: "not-exists",
			want:      []string{"first", "second"},
		},
		{
			name:      "remove the only key",
			keys:      []string{"only"},
			removeKey: "only",
			wantEvict: []string{"only"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var evicted []string
			lru := newKeyLru(len(test.keys), func(key string) {
				evicted = append(evicted, key)
			})

			for _, key := range test.keys {
				lru.add(key)
			}

			lru.remove(test.removeKey)

			assert.Equal(t, len(test.want), lru.evicts.Len())
			assert.Equal(t, len(test.want), len(lru.elements))
			assert.Equal(t, test.wantEvict, evicted)
			for _, key := range test.want {
				_, ok := lru.elements[key]
				assert.True(t, ok, "key %q should still be tracked by lru", key)
			}
		})
	}
}

func TestCacheWithLruDel(t *testing.T) {
	cache, err := NewCache(time.Minute, WithLimit(3))
	assert.Nil(t, err)

	cache.Set("first", "first element")
	cache.Set("second", "second element")
	cache.Set("third", "third element")

	cache.Del("second")

	_, ok := cache.Get("second")
	assert.False(t, ok)
	_, ok = cache.Get("first")
	assert.True(t, ok)
	_, ok = cache.Get("third")
	assert.True(t, ok)

	klru, ok := cache.lruCache.(*keyLru)
	assert.True(t, ok)
	assert.Equal(t, 2, klru.evicts.Len())
	assert.Equal(t, 2, len(klru.elements))
	_, ok = klru.elements["second"]
	assert.False(t, ok)
}

func BenchmarkCache(b *testing.B) {
	const size = 10000
	cache, err := NewCache(time.Hour, WithLimit(size))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(cache.timingWheel.Stop)

	keys := make([]string, size)
	for i := range keys {
		keys[i] = "key:" + strconv.Itoa(i)
		cache.Set(keys[i], i)
	}

	// Measure one cache hit per iteration, updating every hundredth entry.
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			key := keys[i%size]
			cache.Get(key)
			i++
			if i%100 == 0 {
				cache.Set(key, i)
			}
		}
	})
}

func TestCacheExpiryConcurrentWrites(t *testing.T) {
	c, err := NewCache(time.Second)
	assert.Nil(t, err)
	t.Cleanup(c.timingWheel.Stop)

	const count = 2000
	keys := make([]string, count)
	for i := range keys {
		keys[i] = "key-" + strconv.Itoa(i)
	}

	var wg sync.WaitGroup
	deadline := time.Now().Add(3 * time.Second)
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			for i := offset; time.Now().Before(deadline); i++ {
				c.Set(keys[i%count], 1)
			}
		}(worker * 251)
	}
	wg.Wait()

	time.Sleep(3 * time.Second)
	var survivors []string
	for _, key := range keys {
		if _, ok := c.Get(key); ok {
			survivors = append(survivors, key)
		}
	}
	assert.Empty(t, survivors, "cache retained entries beyond TTL")

	time.Sleep(2 * time.Second)
	orphans, scheduled := 0, 0
	for _, key := range keys {
		if _, ok := c.Get(key); ok {
			if _, hasTimer := c.timingWheel.timers.Get(key); hasTimer {
				scheduled++
			} else {
				orphans++
			}
		}
	}
	assert.Equal(t, 0, orphans, "cache retained entries with no expiry timer")
	assert.Equal(t, 0, scheduled, "cache retained entries beyond TTL")
}

func TestCacheExpiryGet(t *testing.T) {
	c, err := NewCache(time.Millisecond * 100)
	assert.Nil(t, err)
	t.Cleanup(c.timingWheel.Stop)

	c.Set("k1", "v1")
	val, ok := c.Get("k1")
	assert.True(t, ok)
	assert.Equal(t, "v1", val)

	time.Sleep(time.Millisecond * 200)
	_, ok = c.Get("k1")
	assert.False(t, ok)
	assert.Equal(t, 0, c.size())
}

