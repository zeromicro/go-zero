package redis

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zeromicro/go-zero/core/stringx"
)

func TestRedisLock(t *testing.T) {
	testFn := func(ctx context.Context) func(client *Redis) {
		return func(client *Redis) {
			key := stringx.Rand()
			firstLock := NewRedisLock(client, key)
			firstLock.SetExpire(5)
			firstAcquire, err := firstLock.Acquire()
			assert.Nil(t, err)
			assert.True(t, firstAcquire)

			secondLock := NewRedisLock(client, key)
			secondLock.SetExpire(5)
			againAcquire, err := secondLock.Acquire()
			assert.Nil(t, err)
			assert.False(t, againAcquire)

			release, err := firstLock.Release()
			assert.Nil(t, err)
			assert.True(t, release)

			endAcquire, err := secondLock.Acquire()
			assert.Nil(t, err)
			assert.True(t, endAcquire)
		}
	}

	t.Run("normal", func(t *testing.T) {
		runOnRedis(t, testFn(nil))
	})

	t.Run("withContext", func(t *testing.T) {
		runOnRedis(t, testFn(context.Background()))
	})
}

func TestRedisLock_Lease(t *testing.T) {
	for _, tc := range []struct {
		name    string
		seconds int
		lease   time.Duration
	}{
		{"default", 0, 500 * time.Millisecond},
		{"configured", 2, 2500 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := miniredis.RunT(t)
			client := MustNewRedis(RedisConf{Host: s.Addr(), Type: NodeType})
			first := NewRedisLock(client, "lock")
			second := NewRedisLock(client, "lock")
			if tc.seconds > 0 {
				first.SetExpire(tc.seconds)
			}

			ok, err := first.Acquire()
			require.NoError(t, err)
			require.True(t, ok)

			s.FastForward(tc.lease - time.Millisecond)
			ok, err = second.Acquire()
			require.NoError(t, err)
			require.False(t, ok)

			s.FastForward(time.Millisecond)
			ok, err = second.Acquire()
			require.NoError(t, err)
			require.True(t, ok)

			ok, err = first.Release()
			require.NoError(t, err)
			require.False(t, ok)
			ok, err = second.Release()
			require.NoError(t, err)
			require.True(t, ok)
		})
	}
}

func TestRedisLock_Renew(t *testing.T) {
	s := miniredis.RunT(t)
	client := MustNewRedis(RedisConf{Host: s.Addr(), Type: NodeType})
	first := NewRedisLock(client, "lock")
	other := NewRedisLock(client, "lock")

	ok, err := first.Acquire()
	require.NoError(t, err)
	require.True(t, ok)

	// Re-acquiring with the same instance within the lease renews it,
	// so the renewed lease expires at 300ms + 500ms = 800ms.
	s.FastForward(300 * time.Millisecond)
	ok, err = first.Acquire()
	require.NoError(t, err)
	require.True(t, ok)

	// Past the original 500ms expiry but within the renewed lease.
	s.FastForward(400 * time.Millisecond)
	ok, err = other.Acquire()
	require.NoError(t, err)
	require.False(t, ok)

	s.FastForward(150 * time.Millisecond)
	ok, err = other.Acquire()
	require.NoError(t, err)
	require.True(t, ok)
}

func TestRedisLock_Expired(t *testing.T) {
	runOnRedis(t, func(client *Redis) {
		key := stringx.Rand()
		redisLock := NewRedisLock(client, key)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := redisLock.AcquireCtx(ctx)
		assert.NotNil(t, err)
	})

	runOnRedis(t, func(client *Redis) {
		key := stringx.Rand()
		redisLock := NewRedisLock(client, key)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := redisLock.ReleaseCtx(ctx)
		assert.NotNil(t, err)
	})
}
