package logx

import (
	"sync/atomic"
	"time"

	"github.com/zeromicro/go-zero/core/syncx"
	"github.com/zeromicro/go-zero/core/timex"
)

type limitedExecutor struct {
	threshold time.Duration
	lastTime  *syncx.AtomicDuration
	discarded uint32
}

func newLimitedExecutor(milliseconds int) *limitedExecutor {
	return &limitedExecutor{
		threshold: time.Duration(milliseconds) * time.Millisecond,
		lastTime:  syncx.NewAtomicDuration(),
	}
}

func (le *limitedExecutor) logOrDiscard(execute func()) {
	if le == nil || le.threshold <= 0 {
		execute()
		return
	}

	now := timex.Now()
	lastTime := le.lastTime.Load()
	if (lastTime != 0 && now-lastTime <= le.threshold) ||
		!le.lastTime.CompareAndSwap(lastTime, now) {
		atomic.AddUint32(&le.discarded, 1)
		return
	}

	if discarded := atomic.SwapUint32(&le.discarded, 0); discarded > 0 {
		Errorf("Discarded %d error messages", discarded)
	}

	execute()
}
