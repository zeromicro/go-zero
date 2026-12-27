package limit

import (
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/redis/redistest"
)

func TestPeriodLimit_Take(t *testing.T) {
	testPeriodLimit(t)
}

func TestPeriodLimit_TakeWithAlign(t *testing.T) {
	testPeriodLimit(t, Align())
}

func TestPeriodLimit_RedisUnavailable(t *testing.T) {
	s := miniredis.RunT(t)

	const (
		seconds = 1
		quota   = 5
	)
	l := NewPeriodLimit(seconds, quota, redis.New(s.Addr()), "periodlimit")
	s.SetError("ERR unavailable")
	val, err := l.Take("first")
	assert.NotNil(t, err)
	assert.Equal(t, 0, val)
}

func testPeriodLimit(t *testing.T, opts ...PeriodOption) {
	store := redistest.CreateRedis(t)

	const (
		seconds = 1
		total   = 100
		quota   = 5
	)
	l := NewPeriodLimit(seconds, quota, store, "periodlimit", opts...)
	var allowed, hitQuota, overQuota int
	for i := 0; i < total; i++ {
		val, err := l.Take("first")
		if err != nil {
			t.Error(err)
		}
		switch val {
		case Allowed:
			allowed++
		case HitQuota:
			hitQuota++
		case OverQuota:
			overQuota++
		default:
			t.Error("unknown status")
		}
	}

	assert.Equal(t, quota-1, allowed)
	assert.Equal(t, 1, hitQuota)
	assert.Equal(t, total-quota, overQuota)
}

func TestQuotaFull(t *testing.T) {
	s := miniredis.RunT(t)

	l := NewPeriodLimit(1, 1, redis.New(s.Addr()), "periodlimit")
	val, err := l.Take("first")
	assert.Nil(t, err)
	assert.Equal(t, HitQuota, val)
}

func TestPeriodLimit_InvalidConfig(t *testing.T) {
	for _, tc := range []struct{ period, quota int }{{-1, 2}, {0, 2}, {1, 0}, {1, -1}} {
		for _, opts := range [][]PeriodOption{nil, {Align()}} {
			l := NewPeriodLimit(tc.period, tc.quota, nil, "invalid", opts...)
			state, err := l.Take("key")
			assert.NoError(t, err)
			assert.Equal(t, OverQuota, state)
		}
	}
}
