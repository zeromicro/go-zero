package syncx

import (
	"errors"
	"time"

	"github.com/zeromicro/go-zero/core/lang"
)

// ErrTimeout is an error that indicates the borrow timeout.
var ErrTimeout = errors.New("borrow timeout")

// A TimeoutLimit is used to borrow with timeouts.
type TimeoutLimit struct {
	limit Limit
}

// NewTimeoutLimit returns a TimeoutLimit.
func NewTimeoutLimit(n int) TimeoutLimit {
	return TimeoutLimit{
		limit: NewLimit(n),
	}
}

// Borrow borrows with given timeout.
func (l TimeoutLimit) Borrow(timeout time.Duration) error {
	if l.TryBorrow() {
		return nil
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	pool := l.limit.pool
	if cap(pool) == 0 {
		// Prevent an unmatched Return from receiving directly from a waiting borrower.
		pool = nil
	}

	// Wait on the pool itself so a concurrent Return cannot be missed.
	select {
	case pool <- lang.Placeholder:
		return nil
	case <-timer.C:
		return ErrTimeout
	}
}

// Return returns a borrow.
func (l TimeoutLimit) Return() error {
	return l.limit.Return()
}

// TryBorrow tries a borrow.
func (l TimeoutLimit) TryBorrow() bool {
	return l.limit.TryBorrow()
}
