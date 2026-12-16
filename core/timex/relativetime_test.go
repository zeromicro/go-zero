package timex

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestRelativeTime(t *testing.T) {
	assert.Positive(t, Now())
	synctest.Test(t, func(t *testing.T) {
		now := Now()
		time.Sleep(time.Millisecond)
		assert.Equal(t, time.Millisecond, Since(now))
	})
}

func BenchmarkTimeSince(b *testing.B) {
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_ = time.Since(time.Now())
	}
}

func BenchmarkTimexSince(b *testing.B) {
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_ = Since(Now())
	}
}
