package limit

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/redis/redistest"
)

func init() {
	logx.Disable()
}

func TestTokenLimit_WithCtx(t *testing.T) {
	s := miniredis.RunT(t)

	const (
		total = 100
		rate  = 5
		burst = 10
	)
	l := NewTokenLimiter(rate, burst, redis.New(s.Addr()), "tokenlimit")

	ctx, cancel := context.WithCancel(context.Background())
	ok := l.AllowCtx(ctx)
	assert.True(t, ok)

	cancel()
	for i := 0; i < total; i++ {
		ok := l.AllowCtx(ctx)
		assert.False(t, ok)
		assert.False(t, l.monitorStarted)
	}
}

func TestTokenLimit_Rescue(t *testing.T) {
	s := miniredis.RunT(t)

	const rate, burst = 5, 10
	l := NewTokenLimiter(rate, burst, redis.New(s.Addr()), "tokenlimit")
	s.SetError("ERR unavailable")

	// Consume the local burst and verify refill while Redis is unavailable.
	now := time.Now()
	assert.True(t, l.AllowN(now, burst))
	assert.False(t, l.AllowN(now, 1))
	l.startMonitor()
	assert.True(t, l.AllowN(now.Add(time.Second), rate))
	assert.False(t, l.AllowN(now.Add(time.Second), 1))

	s.SetError("")
	require.Eventually(t, func() bool {
		return atomic.LoadUint32(&l.redisAlive) == 1
	}, 3*time.Second, 10*time.Millisecond)
	assert.True(t, l.Allow())
	assert.True(t, s.Exists(l.tokenKey))
}

func TestTokenLimit_Take(t *testing.T) {
	store := redistest.CreateRedis(t)
	const rate, burst = 5, 10
	l := NewTokenLimiter(rate, burst, store, "tokenlimit")
	now := time.Unix(100, 0)
	assert.True(t, l.AllowN(now, burst))
	assert.False(t, l.AllowN(now, 1))

	now = now.Add(time.Second)
	assert.True(t, l.AllowN(now, rate))
	assert.False(t, l.AllowN(now, 1))
}

func TestTokenLimit_TakeBurst(t *testing.T) {
	store := redistest.CreateRedis(t)

	const (
		total = 100
		rate  = 5
		burst = 10
	)
	l := NewTokenLimiter(rate, burst, store, "tokenlimit")
	var allowed int
	for i := 0; i < total; i++ {
		if l.Allow() {
			allowed++
		}
	}

	assert.True(t, allowed >= burst)
}

func TestTokenLimit_InvalidConfig(t *testing.T) {
	for _, tc := range []struct{ rate, burst int }{{-1, 1}, {1, 0}, {1, -1}, {0, 1}} {
		t.Run(fmt.Sprintf("%d/%d", tc.rate, tc.burst), func(t *testing.T) {
			l := NewTokenLimiter(tc.rate, tc.burst, nil, "invalid")
			atomic.StoreUint32(&l.redisAlive, 0)
			assert.False(t, l.Allow())
			atomic.StoreUint32(&l.redisAlive, 1)
			assert.False(t, l.AllowCtx(context.Background()))
		})
	}
}

func TestTokenLimit_HighRateRescue(t *testing.T) {
	l := NewTokenLimiter(2_000_000_000, 2, nil, "high")
	atomic.StoreUint32(&l.redisAlive, 0)
	now := time.Unix(100, 0)
	assert.True(t, l.AllowN(now, 2))
	assert.False(t, l.AllowN(now, 1))
}

func TestTokenLimit_SmallBurst(t *testing.T) {
	s := miniredis.RunT(t)
	l := NewTokenLimiter(3, 1, redis.New(s.Addr()), "small")
	now := time.Unix(100, 0)
	assert.True(t, l.AllowN(now, 1))
	assert.True(t, s.Exists(l.tokenKey))
	assert.False(t, l.AllowN(now, 1))
	assert.True(t, l.AllowN(now.Add(time.Second), 1))
}

func TestTokenLimit_NegativeRequest(t *testing.T) {
	store := redistest.CreateRedis(t)
	for _, alive := range []uint32{0, 1} {
		l := NewTokenLimiter(1, 1, store, "negative")
		atomic.StoreUint32(&l.redisAlive, alive)
		now := time.Unix(100, 0)
		assert.True(t, l.AllowN(now, 1))
		assert.False(t, l.AllowN(now, -1))
		assert.False(t, l.AllowN(now, 1))
	}
}
