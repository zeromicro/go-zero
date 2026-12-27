package executors

import (
	"time"

	"github.com/zeromicro/go-zero/core/timex"
)

// delayTicker prevents the first tick from splitting a batch while it is being added.
func delayTicker(pe *PeriodicalExecutor) func() {
	start := make(chan struct{})
	newTicker := pe.newTicker
	pe.newTicker = func(d time.Duration) timex.Ticker {
		<-start
		return newTicker(d)
	}
	return func() { close(start) }
}
