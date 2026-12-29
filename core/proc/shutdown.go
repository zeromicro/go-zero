//go:build linux || darwin || freebsd

package proc

import (
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/threading"
)

const (
	// defaultWrapUpTime is the default time to wait before calling wrap up listeners.
	defaultWrapUpTime = time.Second
	// defaultWaitTime is the default time to wait before force quitting.
	// why we use 5500 milliseconds is because most of our queues are blocking mode with 5 seconds
	defaultWaitTime = 5500 * time.Millisecond
)

var (
	wrapUpListeners   = new(listenerManager)
	shutdownListeners = new(listenerManager)
	wrapUpTime        = defaultWrapUpTime
	waitTime          = defaultWaitTime
	shutdownLock      sync.Mutex
)

// ShutdownConf defines the shutdown configuration for the process.
type ShutdownConf struct {
	// WrapUpTime is the time to wait before calling shutdown listeners.
	WrapUpTime time.Duration `json:",default=1s"`
	// WaitTime is the time to wait before force quitting.
	WaitTime time.Duration `json:",default=5.5s"`
}

// AddShutdownListener adds fn as a shutdown listener.
// The returned func can be used to wait for fn getting called.
func AddShutdownListener(fn func()) (waitForCalled func()) {
	waitForCalled, _ = RegisterShutdownListener(fn)
	return waitForCalled
}

// RegisterShutdownListener adds a shutdown listener and returns a wait function
// and a function to remove it if shutdown has not started.
func RegisterShutdownListener(fn func()) (wait, unregister func()) {
	return shutdownListeners.addListener(fn)
}

// AddWrapUpListener adds fn as a wrap up listener.
// The returned func can be used to wait for fn getting called.
func AddWrapUpListener(fn func()) (waitForCalled func()) {
	waitForCalled, _ = wrapUpListeners.addListener(fn)
	return waitForCalled
}

// SetTimeToForceQuit sets the waiting time before force quitting.
func SetTimeToForceQuit(duration time.Duration) {
	shutdownLock.Lock()
	defer shutdownLock.Unlock()
	waitTime = duration
}

func Setup(conf ShutdownConf) {
	shutdownLock.Lock()
	defer shutdownLock.Unlock()

	if conf.WrapUpTime > 0 {
		wrapUpTime = conf.WrapUpTime
	}
	if conf.WaitTime > 0 {
		waitTime = conf.WaitTime
	}
}

// Shutdown calls the registered shutdown listeners, only for test purpose.
func Shutdown() {
	shutdownListeners.notifyListeners()
}

// WrapUp wraps up the process, only for test purpose.
func WrapUp() {
	wrapUpListeners.notifyListeners()
}

func gracefulStop(signals chan os.Signal, sig syscall.Signal) {
	signal.Stop(signals)

	logx.Infof("Got signal %d, shutting down...", sig)
	go wrapUpListeners.notifyListeners()

	shutdownLock.Lock()
	delayTime := wrapUpTime
	shutdownLock.Unlock()

	time.Sleep(delayTime)
	go shutdownListeners.notifyListeners()

	shutdownLock.Lock()
	quitTime := waitTime
	remainingTime := waitTime - wrapUpTime
	shutdownLock.Unlock()

	time.Sleep(remainingTime)
	logx.Infof("Still alive after %v, going to force kill the process...", quitTime)
	_ = syscall.Kill(syscall.Getpid(), sig)
}

type listener struct {
	run func()
}

type listenerManager struct {
	notifyLock sync.Mutex
	lock       sync.Mutex
	waitGroup  *sync.WaitGroup
	listeners  []*listener
}

func (lm *listenerManager) addListener(fn func()) (wait, unregister func()) {
	lm.lock.Lock()
	defer lm.lock.Unlock()

	// Waiters belong to this batch, even when a new batch is registered
	// while the current callbacks are still running.
	if len(lm.listeners) == 0 {
		lm.waitGroup = new(sync.WaitGroup)
	}
	wg := lm.waitGroup
	wg.Add(1)
	l := &listener{run: func() {
		defer wg.Done()
		fn()
	}}
	lm.listeners = append(lm.listeners, l)

	return wg.Wait, func() {
		lm.lock.Lock()
		defer lm.lock.Unlock()

		if i := slices.Index(lm.listeners, l); i >= 0 {
			lm.listeners = slices.Delete(lm.listeners, i, i+1)
			wg.Done()
		}
	}
}

func (lm *listenerManager) notifyListeners() {
	// Serialize notifications without holding the registration lock across callbacks.
	lm.notifyLock.Lock()
	defer lm.notifyLock.Unlock()

	lm.lock.Lock()
	listeners := lm.listeners
	lm.listeners = nil
	lm.lock.Unlock()

	group := threading.NewRoutineGroup()
	for _, listener := range listeners {
		group.RunSafe(listener.run)
	}
	group.Wait()
}
